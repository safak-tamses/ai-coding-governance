package github

import "testing"

func TestParseFiles(t *testing.T) {
	data := []byte(`[{"filename":"src/A.java","status":"modified"},{"filename":"old.txt","status":"removed"},{"filename":"B.java","status":"added"}]`)
	files, err := ParseFiles(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0] != "src/A.java" || files[1] != "B.java" {
		t.Fatalf("expected non-removed files, got %+v", files)
	}
}
