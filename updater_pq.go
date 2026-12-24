//go:build mygo_updates_pq && !js

package mygo

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/update"
	"github.com/Gaurav-Gosain/mygo/v2/internal/update/pq"
)

func init() { verifyPostQuantum = verifyFilePostQuantum }

// verifyFilePostQuantum is verifyPostQuantum in builds with updates.
func verifyFilePostQuantum(keys string, f update.File, digest []byte, sigs []update.Signature) error {
	k, err := pq.ParseKeys(keys)
	if err != nil {
		return err
	}
	return pq.VerifyFile(k, f, digest, sigs)
}
