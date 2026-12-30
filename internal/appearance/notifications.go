package appearance

type Notifications struct {
	Scale         int         `json:"scale"`
	Opacity       int         `json:"opacity"`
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
	return Notifications{Scale: 100, Opacity: 100, Sound: true, RedBoost: true, Focus: true, Precision: true, ScorchingStar: true, Seconds: 5, Tokens: 5}
}

func (n Notifications) Valid() bool {
	return ValidWatermarkScale(n.Scale) && ValidOpacity(n.Opacity) && n.Seconds >= 1 && n.Seconds <= 15 && n.Tokens >= 1 && n.Tokens <= 30 && n.Position.Valid()
}
