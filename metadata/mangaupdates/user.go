package mangaupdates

import (
	"strconv"

	"github.com/luevano/libmangal/metadata"
)

var _ metadata.User = (*User)(nil)

// User is the user model for MangaUpdates.
//
// Note that User fields don't match the method names
// to avoid collisions with the interface.
type User struct {
	UserID     int64  `json:"user_id"`
	Username   string `json:"username"`
	ProfileURL string `json:"url"`
	Picture    struct {
		URL string `json:"url"`
	} `json:"avatar"`
}

// String is "`Name` (`ID`)".
func (u *User) String() string {
	return u.Username + " (" + strconv.FormatInt(u.UserID, 10) + ")"
}

// ID is the id of the user.
func (u *User) ID() int {
	return int(u.UserID)
}

// Name of the user.
func (u *User) Name() string {
	return u.Username
}

// About is empty, the profile has no about section.
func (u *User) About() string {
	return ""
}

// Avatar is the URL of the avatar image.
func (u *User) Avatar() string {
	return u.Picture.URL
}

// URL is the user's URL on the website.
func (u *User) URL() string {
	return u.ProfileURL
}

// Source provider of the user.
func (u *User) Source() metadata.IDSource {
	return metadata.IDSourceMangaUpdates
}

// ScoreFormat is the only one, 1.0 to 10.0 (metadata.ScoreFormatter).
func (u *User) ScoreFormat() metadata.ScoreFormat {
	return metadata.ScoreMangaUpdates
}
