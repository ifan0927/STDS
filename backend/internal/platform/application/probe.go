package application

import "context"

func ProbeReadUser(ctx context.Context, store UserStore, id string) (UserRecord, error) {
	return store.UserByID(ctx, id)
}
