//go:build windows

package voice

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

// Supported reports whether this build can capture microphone audio.
func Supported() bool { return true }

// capture runs one WASAPI shared-mode event-driven capture session on the
// default input device. It signals ready once audio is flowing (or with the
// setup error, in which case nothing is sent on done), then accumulates PCM
// until ctx is cancelled and delivers the assembled WAV on done.
//
// The COM ceremony mirrors the verified go-wca CaptureSharedEventDriven
// example, including forcing the mix format's WFormatTag to integer PCM —
// the shared-mode engine on this stack accepts it. The device still picks the
// rate, depth, and channel count, so the assembled samples are converted to
// the transport format (16 kHz mono) before they leave this goroutine.
func capture(ctx context.Context, ready chan<- error, done chan<- captureResult) {
	// One COM apartment per capture; apartment threading is per OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		ready <- fmt.Errorf("voice: initialize COM: %w", err)
		return
	}
	defer ole.CoUninitialize()

	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
		ready <- fmt.Errorf("voice: create device enumerator: %w", err)
		return
	}
	defer mmde.Release()

	var mmd *wca.IMMDevice
	if err := mmde.GetDefaultAudioEndpoint(wca.ECapture, wca.EConsole, &mmd); err != nil {
		ready <- fmt.Errorf("voice: no default input device: %w", err)
		return
	}
	defer mmd.Release()

	var ac *wca.IAudioClient
	if err := mmd.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &ac); err != nil {
		ready <- fmt.Errorf("voice: activate audio client: %w", err)
		return
	}
	defer ac.Release()

	var wfx *wca.WAVEFORMATEX
	if err := ac.GetMixFormat(&wfx); err != nil {
		ready <- fmt.Errorf("voice: get mix format: %w", err)
		return
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(wfx)))

	wfx.WFormatTag = 1
	wfx.NBlockAlign = (wfx.WBitsPerSample / 8) * wfx.NChannels
	wfx.NAvgBytesPerSec = wfx.NSamplesPerSec * uint32(wfx.NBlockAlign)
	wfx.CbSize = 0

	var defaultPeriod, minimumPeriod wca.REFERENCE_TIME
	if err := ac.GetDevicePeriod(&defaultPeriod, &minimumPeriod); err != nil {
		ready <- fmt.Errorf("voice: get device period: %w", err)
		return
	}
	if err := ac.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, wca.AUDCLNT_STREAMFLAGS_EVENTCALLBACK, defaultPeriod, 0, wfx, nil); err != nil {
		ready <- fmt.Errorf("voice: initialize audio client: %w", err)
		return
	}

	audioReadyEvent := wca.CreateEventExA(0, 0, 0, wca.EVENT_MODIFY_STATE|wca.SYNCHRONIZE)
	defer wca.CloseHandle(audioReadyEvent)

	if err := ac.SetEventHandle(audioReadyEvent); err != nil {
		ready <- fmt.Errorf("voice: set event handle: %w", err)
		return
	}

	var acc *wca.IAudioCaptureClient
	if err := ac.GetService(wca.IID_IAudioCaptureClient, &acc); err != nil {
		ready <- fmt.Errorf("voice: get capture client: %w", err)
		return
	}
	defer acc.Release()

	if err := ac.Start(); err != nil {
		ready <- fmt.Errorf("voice: start capture: %w", err)
		return
	}
	ready <- nil

	pcm, err := captureLoop(ctx, acc, wfx, audioReadyEvent)
	if stopErr := ac.Stop(); err == nil && stopErr != nil {
		err = fmt.Errorf("voice: stop capture: %w", stopErr)
	}
	if err != nil {
		done <- captureResult{err: err}
		return
	}
	wav, err := wavMono16k(pcm, int(wfx.NSamplesPerSec), int(wfx.WBitsPerSample), int(wfx.NChannels))
	if err != nil {
		done <- captureResult{err: err}
		return
	}
	done <- captureResult{wav: wav}
}

// captureLoop drains the capture buffer each time the audio-ready event
// fires, until ctx is cancelled. Cancellation is the normal way a recording
// ends, so it is not an error.
func captureLoop(ctx context.Context, acc *wca.IAudioCaptureClient, wfx *wca.WAVEFORMATEX, audioReadyEvent uintptr) ([]byte, error) {
	var output []byte
	var b *byte
	var data *byte
	var availableFrameSize uint32
	var flags uint32
	var devicePosition uint64
	var qcpPosition uint64

	isCapturing := true
	errorChan := make(chan error, 1)
	var loopErr error

	for isCapturing {
		go func() {
			errorChan <- watchEvent(ctx, audioReadyEvent)
		}()

		select {
		case <-ctx.Done():
			isCapturing = false
			<-errorChan
		case err := <-errorChan:
			if err != nil {
				isCapturing = false
				if !errors.Is(err, context.Canceled) {
					loopErr = err
				}
				break
			}
			if err := acc.GetBuffer(&data, &availableFrameSize, &flags, &devicePosition, &qcpPosition); err != nil {
				continue
			}
			if availableFrameSize == 0 {
				continue
			}

			start := unsafe.Pointer(data)
			lim := int(availableFrameSize) * int(wfx.NBlockAlign)
			buf := make([]byte, lim)
			for n := 0; n < lim; n++ {
				b = (*byte)(unsafe.Pointer(uintptr(start) + uintptr(n)))
				buf[n] = *b
			}
			output = append(output, buf...)

			if err := acc.ReleaseBuffer(availableFrameSize); err != nil {
				return output, fmt.Errorf("voice: release buffer: %w", err)
			}
		}
	}
	return output, loopErr
}

// watchEvent resolves when the audio-ready event fires or ctx is done —
// whichever comes first.
func watchEvent(ctx context.Context, event uintptr) error {
	errorChan := make(chan error, 1)
	go func() {
		errorChan <- eventEmitter(event)
	}()
	select {
	case err := <-errorChan:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func eventEmitter(event uintptr) error {
	if dw := wca.WaitForSingleObject(event, wca.INFINITE); dw != 0 {
		return errors.New("voice: failed to watch audio-ready event")
	}
	return nil
}
