package service

import "testing"

func TestResolveImageVariants(t *testing.T) {
	for _, test := range []struct{ original, small string }{
		{"/uploads/photo.png?v=1.2#hero", "/uploads/photo_sm.jpg?v=1.2#hero"},
		{"https://www.northstarvisa.com/uploads/a%20b.webp?r=1.2#p", "https://www.northstarvisa.com/uploads/a%20b_sm.jpg?r=1.2#p"},
		{"//northstarvisa.com/uploads/banner.v2.JPG", "//northstarvisa.com/uploads/banner.v2_sm.jpg"},
	} {
		got := ResolveImageVariants(test.original, UploadContextCase)
		if len(got) != 3 || got["sm"].Width != 400 || got["sm"].URL != test.small {
			t.Errorf("case variants for %q = %+v", test.original, got)
		}
	}
	for _, original := range []string{
		"", "/assets/hero.jpg", "/uploads/logo.svg", "/uploads/.png", "/uploads/a%2Fb.jpg",
		"/uploads/../private.jpg", "https://northstarvisa.com.example.org/uploads/a.png",
		"ftp://northstarvisa.com/uploads/a.png", "//user@northstarvisa.com/uploads/a.png",
	} {
		if got := ResolveImageVariants(original, UploadContextProject); got != nil {
			t.Errorf("unexpected variants for %q: %v", original, got)
		}
	}
}
