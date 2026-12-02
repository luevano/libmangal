package anilist

// queryCommon common manga query used for getting manga by id or searching it by name
const queryCommon = `
id
idMal
title {
	romaji
	english
	native
}
description(asHtml: false)
averageScore
tags {
	name
	description
	rank
}
genres
coverImage {
	extraLarge
	large
	medium
	color
}
bannerImage
characters (page: 1, perPage: 10, role: MAIN) {
	nodes {
		id
		name {
			full
			native
		}
	}
}
startDate {
	year
	month
	day
}
endDate {
	year
	month
	day
}
staff {
	edges {
	  role
	  node {
		name {
		  full
		}
	  }
	}
}
status
synonyms
siteUrl
chapters
countryOfOrigin
isAdult
externalLinks {
	url
}
`

const querySearchByName = `
query ($query: String) {
	Page (page: 1, perPage: 30) {
		media (search: $query, type: MANGA, format_not_in: [NOVEL]) {
			` + queryCommon + `
		}
	}
}`

const querySearchByID = `
query ($id: Int) {
	Media (id: $id, type: MANGA) {
		` + queryCommon + `
	}
}`

// viewer is the currently authenticated user
const queryViewer = `
query {
	Viewer {
		id
		name
		about(asHtml: false)
		avatar {
			large
			medium
		}
		bannerImage
		options {
			titleLanguage
			displayAdultContent
			profileColor
			timezone
		}
		mediaListOptions {
			scoreFormat
		}
		siteUrl
		createdAt
		updatedAt
		previousNames {
			name
			createdAt
			updatedAt
		}
	}
}`

// queryListEntry is the authenticated user's list entry of a manga, null if not in the list
const queryListEntry = `
query ($id: Int) {
	Media (id: $id, type: MANGA) {
		chapters
		mediaListEntry {
			id
			progress
			status
			score(format: POINT_100)
			private
			startedAt {
				year
				month
				day
			}
			completedAt {
				year
				month
				day
			}
		}
	}
}`

// mutationSaveProgress keeps the entry's status
const mutationSaveProgress = `
mutation ($id: Int, $progress: Int) {
	SaveMediaListEntry (mediaId: $id, progress: $progress) {
		id
	}
}`

// mutationAddProgress adds the manga to the list as being read
const mutationAddProgress = `
mutation ($id: Int, $progress: Int) {
	SaveMediaListEntry (mediaId: $id, progress: $progress, status: CURRENT) {
		id
	}
}`

// mutationSetListEntry sets what's given: a variable left out leaves its field as it is,
// a date with every part null clears it
const mutationSetListEntry = `
mutation ($id: Int, $progress: Int, $startedAt: FuzzyDateInput, $completedAt: FuzzyDateInput, $status: MediaListStatus, $scoreRaw: Int, $private: Boolean) {
	SaveMediaListEntry (mediaId: $id, progress: $progress, startedAt: $startedAt, completedAt: $completedAt, status: $status, scoreRaw: $scoreRaw, private: $private) {
		id
	}
}`

// mutationDeleteListEntry deletes a list entry by its own id
const mutationDeleteListEntry = `
mutation ($id: Int) {
	DeleteMediaListEntry (id: $id) {
		deleted
	}
}`
