package pickfile

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/ricochet2200/glimmer/core"
)

// Ask is what to ask for.
type Ask struct {
	// Title is that of the dialog on the desktop. A browser has its own.
	Title string
	// Endings are those of the files that the dialog offers first, each with its dot. The
	// person can choose another file all the same. None offers all files.
	Endings []string
	// Most is how large the file may be, in bytes. It has to be said: 0 takes an empty file only.
	Most int64
}

// chosen is a file that the person chose.
type chosen struct {
	name string
	size int64
	read func() ([]byte, error) // waits for the disk, at most size bytes
}

// Read opens the dialog over host and gives done what is in the file. post runs a function on
// the UI goroutine.
//
// **Requires:** a press or a key just before, without which a browser opens nothing.
// **On a file that is too large, or cannot be read:** done has its name and why, in words that
// go on from the name.
func Read(host core.Widget, a Ask, post func(func()), done func(name string, data []byte, err error)) {
	pick(host, a, func(c chosen, err error) {
		if err == nil && c.size > a.Most {
			err = fmt.Errorf("it is larger than %s", size(a.Most))
		}
		if err != nil {
			post(func() { done(c.name, nil, plain(err)) })
			return
		}
		go func() {
			data, err := c.read()
			post(func() { done(c.name, data, plain(err)) })
		}()
	})
}

func size(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// plain is an error of the disk without the path, which the person has just chosen.
func plain(err error) error {
	var at *fs.PathError
	if errors.As(err, &at) {
		return at.Err
	}
	return err
}
