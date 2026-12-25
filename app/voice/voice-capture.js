// The voice capture AudioWorklet processor (loaded by capture_js.go). It
// interleaves each render quantum's channels into one Float32Array and,
// batched to roughly 85 ms of audio, posts it to the Go handler on the
// node's port; it runs on the audio rendering thread, off the page's main
// thread.
class VoiceCaptureProcessor extends AudioWorkletProcessor {
  constructor() {
    super();
    this.chunks = [];
    this.count = 0;
  }
  process(inputs) {
    const input = inputs[0];
    if (!input || input.length === 0 || !input[0] || input[0].length === 0) {
      return true;
    }
    const nCh = input.length;
    const n = input[0].length;
    const out = new Float32Array(n * nCh);
    for (let i = 0; i < n; i++) {
      for (let c = 0; c < nCh; c++) {
        out[i * nCh + c] = input[c] ? input[c][i] : 0;
      }
    }
    this.chunks.push(out);
    this.count += out.length;
    if (this.count >= 8192) {
      const merged = new Float32Array(this.count);
      let off = 0;
      for (const chunk of this.chunks) {
        merged.set(chunk, off);
        off += chunk.length;
      }
      this.port.postMessage({ channels: nCh, data: merged });
      this.chunks = [];
      this.count = 0;
    }
    return true;
  }
}
registerProcessor('voice-capture', VoiceCaptureProcessor);
