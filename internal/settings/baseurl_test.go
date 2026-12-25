package settings

import "testing"

func TestValidateBaseURL(t *testing.T) {
	for _, ok := range []string{"", "http://127.0.0.1:11434", "http://host.docker.internal:11436", "http://ollama:11434", "http://192.168.1.5:11434", "https://api.openai.com/v1"} {
		if err := ValidateBaseURL(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"redis:6379", "file:///etc/passwd", "gopher://redis:6379", "http://", "http://redis:6379", "http://MINIO.:9000", "http://agent:8088", "http://169.254.169.254/latest", "http://[fe80::1]/", "http://0.0.0.0:3000", "http://user:pw@example.com", "http://example.com/?a=1"} {
		if err := ValidateBaseURL(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
