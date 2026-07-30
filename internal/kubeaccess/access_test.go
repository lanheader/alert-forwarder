package kubeaccess

import (
	"strings"
	"testing"
)

func TestNormalizeModeKeepsLegacyBehavior(t *testing.T) {
	tests := []struct {
		mode string
		url  string
		want string
	}{
		{want: ModeInCluster},
		{url: "https://kubernetes.example.com", want: ModeConfigured},
		{mode: ModeInCluster, url: "https://ignored.example.com", want: ModeInCluster},
		{mode: ModeConfigured, want: ModeConfigured},
	}
	for _, test := range tests {
		if got := NormalizeMode(test.mode, test.url); got != test.want {
			t.Fatalf("NormalizeMode(%q, %q) = %q, want %q", test.mode, test.url, got, test.want)
		}
	}
}

func TestResolveConfiguredConnection(t *testing.T) {
	resolved, err := Resolve(Settings{
		ConnectionMode:     ModeConfigured,
		URL:                " https://kubernetes.example.com/ ",
		Timeout:            "8s",
		BearerToken:        " token ",
		InsecureSkipVerify: true,
		CAFile:             " /tmp/ca.crt ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.URL != "https://kubernetes.example.com" || resolved.BearerToken != "token" || resolved.CAFile != "/tmp/ca.crt" || resolved.Timeout != "8s" || !resolved.InsecureSkipVerify {
		t.Fatalf("unexpected resolved settings: %#v", resolved)
	}
}

func TestResolveConfiguredConnectionRequiresURL(t *testing.T) {
	_, err := Resolve(Settings{ConnectionMode: ModeConfigured})
	if err == nil || !strings.Contains(err.Error(), "地址不能为空") {
		t.Fatalf("expected configured URL error, got %v", err)
	}
}
