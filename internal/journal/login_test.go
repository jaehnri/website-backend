package journal

import "testing"

func TestNewLogin(t *testing.T) {
	t.Setenv(AuthorEmailsEnv, "me@gmail.com, me@work.com,other@gmail.com")
	if emails := newLogin().emails; len(emails) != 3 || emails[1] != "me@work.com" {
		t.Errorf("got %q", emails)
	}

	t.Setenv(AuthorEmailsEnv, "")
	if emails := newLogin().emails; len(emails) != 0 {
		t.Errorf("got %q, want nobody", emails)
	}
}
