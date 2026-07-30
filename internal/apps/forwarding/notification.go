package forwarding

import "time"

type Notification struct {
	Source            string
	Status            string
	AlertCount        int
	RawWebhook        AlertmanagerWebhook
	CommonLabels      map[string]string
	CommonAnnotations map[string]string
	Alerts            []NormalizedAlert
	Level             string
	Color             string
	Title             string
	Summary           string
	Description       string
	StartsAt          time.Time
	EndsAt            time.Time
	GeneratorURL      string
}

type NormalizedAlert struct {
	Status       string
	Labels       map[string]string
	Annotations  map[string]string
	StartsAt     time.Time
	EndsAt       time.Time
	GeneratorURL string
	Fingerprint  string
}
