package gitlab

import "testing"

func TestParseChanges(t *testing.T) {
	data := []byte(`{"changes":[{"new_path":"a.go","deleted_file":false},{"new_path":"b.go","deleted_file":true}]}`)
	files, err := ParseChanges(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "a.go" {
		t.Fatalf("expected [a.go], got %+v", files)
	}
}
