package serverproject

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/viewer"
)

// viewerFile is what Who remembers.
type viewerFile struct{ Token, ID string }

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte("viewer " + token))
	return hex.EncodeToString(sum[:])
}

// Known is what Who has remembered about token in file, "" for nothing. It asks nobody, so
// it also knows the person of a token that the server takes no more.
func Known(file, token string) string {
	var f viewerFile
	if b, err := os.ReadFile(file); err != nil || json.Unmarshal(b, &f) != nil || f.Token != tokenHash(token) {
		return ""
	}
	return f.ID
}

// Who is the id of the person with that token. ask asks the server (viewer.ID); its
// answer is remembered in file, with a hash of the token, for when the server cannot be
// reached. It blocks.
//
// **On error:** projectsync.ErrSignedOut: the server does not take the token. ErrOffline:
// it did not answer, and has not been asked before.
func Who(ctx context.Context, file, token string, ask func(context.Context) (string, error)) (string, error) {
	id, err := ask(ctx)
	var rejected gql.AuthError
	if errors.Is(err, viewer.ErrNoViewer) || errors.As(err, &rejected) {
		return "", &projectsync.RemoteError{Op: "viewer", Kind: projectsync.ErrSignedOut}
	}
	if err != nil {
		if id := Known(file, token); id != "" {
			return id, nil
		}
		return "", &projectsync.RemoteError{Op: "viewer", Kind: projectsync.ErrOffline, Message: err.Error()}
	}
	if b, err := json.Marshal(viewerFile{tokenHash(token), id}); err == nil && os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		_ = atomicfile.Write(file, b, 0o600) // without it the next start needs the server
	}
	return id, nil
}
