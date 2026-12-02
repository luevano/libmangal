package anilist

import "github.com/luevano/libmangal/metadata"

type byIDData struct {
	Media *Manga `json:"media"`
}

type mangasData struct {
	Page struct {
		Media medias `json:"media"`
	} `json:"page"`
}

type medias []*Manga

// GetAsMetas skips null medias (AniList can send them, e.g. for a deleted media), each
// gets the tag rank threshold.
func (m medias) GetAsMetas(tagRankMin int) []metadata.Metadata {
	mangas := make([]metadata.Metadata, 0, len(m))
	for _, n := range m {
		if n != nil {
			n.TagRankMin = tagRankMin
			mangas = append(mangas, n)
		}
	}
	return mangas
}

type fuzzyDate struct {
	Year  *int `json:"year"`
	Month *int `json:"month"`
	Day   *int `json:"day"`
}

type listEntryData struct {
	Media *struct {
		Chapters       int `json:"chapters"`
		MediaListEntry *struct {
			ID          int       `json:"id"`
			Progress    int       `json:"progress"`
			Status      string    `json:"status"`
			Score       float64   `json:"score"`
			Private     bool      `json:"private"`
			StartedAt   fuzzyDate `json:"startedAt"`
			CompletedAt fuzzyDate `json:"completedAt"`
		} `json:"mediaListEntry"`
	} `json:"media"`
}

type deleteListEntryData struct {
	DeleteMediaListEntry struct {
		Deleted bool `json:"deleted"`
	} `json:"DeleteMediaListEntry"`
}

type setProgressData struct {
	SaveMediaListEntry struct {
		ID int `json:"id"`
	} `json:"SaveMediaListEntry"`
}

type userData struct {
	Viewer *User `json:"viewer"`
}
