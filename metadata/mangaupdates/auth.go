package mangaupdates

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/luevano/libmangal/metadata"
)

// Token is a session of the API, sent as a bearer token. The docs give it no lifetime
// and no way to renew it: it works until the API answers 401.
type Token struct {
	SessionToken string `json:"session_token"`
	// UID is the user's id.
	UID int64 `json:"uid"`
}

// PasswordToken gets a session token with the user's name and password. A wrong one
// matches metadata.ErrUnauthorized.
//
// Like the metadata.Provider methods (Login, Search, ...) it takes a context and has no
// plain variant, same for LoginPassword.
func (p *MangaUpdates) PasswordToken(ctx context.Context, username, password string) (Token, error) {
	var res struct {
		Context Token `json:"context"`
	}
	body := map[string]string{"username": username, "password": password}
	if err := p.request(ctx, http.MethodPut, "account/login", body, &res); err != nil {
		return Token{}, fmt.Errorf("get token: %w", err)
	}
	if res.Context.SessionToken == "" {
		return Token{}, errors.New("get token: mangaupdates: no session token in the response")
	}
	return res.Context, nil
}

// LoginPassword gets a session token with the user's name and password and logs in with
// it. The token is returned to be saved (Login).
func (p *MangaUpdates) LoginPassword(ctx context.Context, username, password string) (Token, error) {
	token, err := p.PasswordToken(ctx, username, password)
	if err != nil {
		return Token{}, fmt.Errorf("login: %w", err)
	}
	if err := p.Login(ctx, token.SessionToken); err != nil {
		return Token{}, err
	}
	return token, nil
}

// Authenticated returns true if the Provider is
// currently authenticated (user logged in).
func (p *MangaUpdates) Authenticated() bool {
	return p.session.Token() != ""
}

// User returns the currently authenticated user.
//
// nil User means non-authenticated.
func (p *MangaUpdates) User() metadata.User {
	_, user := p.session.Get()
	if user == nil {
		return nil
	}
	return user
}

// Login authorizes an user with the given session token. When it fails the provider is
// logged out.
func (p *MangaUpdates) Login(ctx context.Context, token string) error {
	err := p.session.Login(token, func() (*User, error) {
		var user User
		if err := p.request(ctx, http.MethodGet, "account/profile", nil, &user); err != nil {
			return nil, fmt.Errorf("get user: %w", err)
		}
		return &user, nil
	})
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	return nil
}

// Logout forgets the session here, the token isn't revoked.
func (p *MangaUpdates) Logout() error {
	if !p.session.Logout() {
		return fmt.Errorf("logout: mangaupdates: %w", metadata.ErrUnauthorized)
	}
	return nil
}
