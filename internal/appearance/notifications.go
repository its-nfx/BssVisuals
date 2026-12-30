package appearance

type Notifications struct {
	Enabled       bool        `json:"enabled"`
	Sound         bool        `json:"sound"`
	RedBoost      bool        `json:"redBoost"`
	Focus         bool        `json:"focus"`
	Precision     bool        `json:"precision"`
	ScorchingStar bool        `json:"scorchingStar"`
	Seconds       int         `json:"seconds"`
	Tokens        int         `json:"tokens"`
	Position      HUDPosition `json:"position"`
}

func DefaultNotifications() Notifications {
	return Notifications{Sound: true, RedBoost: true, Focus: true, Precision: true, ScorchingStar: true, Seconds: 5, Tokens: 5}
}

func (n Notifications) Valid() bool {
	return n.Seconds >= 1 && n.Seconds <= 15 && n.Tokens >= 1 && n.Tokens <= 30 && n.Position.Valid()
}
