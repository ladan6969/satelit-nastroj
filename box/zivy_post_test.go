package box

import (
	"net/url"
	"os"
	"testing"
)

func TestZivyPost(t *testing.T) {
	if os.Getenv("SAT_TEST_IP") == "" || os.Getenv("SAT_POST") == "" {
		t.Skip()
	}
	if err := Pripoj(os.Getenv("SAT_TEST_IP"), os.Getenv("SAT_TEST_HESLO")); err != nil {
		t.Fatal(err)
	}
	t.Log("webif:", webif())
	h := "('0', 'Skylink Czech Republic', True, True, False, False)"
	t.Log(APIPost("/api/saveconfig", "key=config.misc.fastscan.last_configuration&value="+url.QueryEscape(h)))
}
