package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/feature"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

// errUsage is returned for a command the binary does not know.
var errUsage = errors.New("usage: crew-system [admin grant <user-id>]")

// command runs a one-off command given on the command line instead of serving:
//
//	crew-system admin grant <user-id>   grants the first platform Administrator (sign_in)
//
// connect opens the database only once the command is known.
func command(ctx context.Context, flags feature.Flags, args []string,
	connect func(context.Context) (audit.Beginner, func(), error)) error {
	switch {
	case flags.SignIn && len(args) == 3 && args[0] == "admin" && args[1] == "grant":
		var userID pgtype.UUID
		if err := userID.Scan(args[2]); err != nil {
			return fmt.Errorf("user id %q: %w", args[2], err)
		}
		conn, closeConn, err := connect(ctx)
		if err != nil {
			return err
		}
		defer closeConn()
		if err := platform.GrantAdministrator(ctx, conn, userID); err != nil {
			return err
		}
		slog.InfoContext(ctx, "granted Administrator", "user_id", args[2])
		return nil
	}
	return errUsage
}
