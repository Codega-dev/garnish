package projectfs

import "errors"

// Root is the folder of the mounted repository.
const Root = "/repo"

// ErrOtherTab is Mount's answer while another tab or window of this browser has the
// person's repository.
var ErrOtherTab = errors.New("projectfs: the repository is open in another tab")

// ErrUnreadable is Mount's answer when this browser keeps files and the person's copy
// could not be read: its storage did not answer in time or failed, or a newer version
// of the app wrote it. The copy is as it was; it may hold work that is nowhere else.
var ErrUnreadable = errors.New("projectfs: this browser's copy of the repository cannot be read")
