package domain

type PlaybackSession struct {
	TrackURI   string          `json:"trackUri"`
	ContextURI string          `json:"contextUri"`
	Queue      []Track         `json:"queue,omitempty"`
	List       *SessionList    `json:"list,omitempty"`
	Station    *SessionStation `json:"station,omitempty"`
	Handoff    *SessionHandoff `json:"handoff,omitempty"`
}

type SessionList struct {
	Source     string  `json:"source"`
	Tracks     []Track `json:"tracks"`
	Order      []int   `json:"order"`
	Cursor     int     `json:"cursor"`
	NextOffset int     `json:"nextOffset,omitempty"`
	Shuffled   bool    `json:"shuffled,omitempty"`
	Wrap       bool    `json:"wrap,omitempty"`
	Detached   bool    `json:"detached,omitempty"`
}

type SessionStation struct {
	URI  string `json:"uri"`
	Seed *Track `json:"seed,omitempty"`
}

type SessionHandoff struct {
	Track    Track `json:"track"`
	FromList bool  `json:"fromList,omitempty"`
}

func (s PlaybackSession) IsEmpty() bool {
	return len(s.Queue) == 0 && s.List == nil && s.Station == nil && s.Handoff == nil
}
