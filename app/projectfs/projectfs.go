package projectfs

import "errors"

// Root is the folder of the mounted repository.
const Root = "/repo"

// ErrOtherTab is Mount's answer while another tab or window of this browser has the
// person's repository.
var ErrOtherTab = errors.New("projectfs: the repository is open in another tab")
