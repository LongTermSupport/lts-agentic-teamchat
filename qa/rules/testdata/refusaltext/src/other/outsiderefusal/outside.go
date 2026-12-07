// Package outsiderefusal is outside teamchat, so it is not judged. It cannot import exits, an
// internal package of teamchat, so it puts a refusal's reason in an error of its own.
package outsiderefusal

import (
	"errors"

	"fix/proto"
)

func outside(re *proto.RefusalError) error {
	return errors.New("refused (" + re.Reason + ")")
}
