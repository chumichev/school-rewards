package api

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
)

func pngBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 30, 20))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func (c *client) upload(fields map[string]string, data []byte) resp {
	c.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "photo.png")
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", c.e.srv.URL+"/api/files", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, b}
}

func TestFilesAccess(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	var petya struct{ ID int64 }
	f.admin.must(201, "POST", "/api/children", map[string]string{"name": "Петя", "login": "petya", "pin": "5678"}).decode(t, &petya)

	// The child photographs homework; it is stored under the child regardless of child_id sent.
	child := e.client().login("masha", "1234")
	r := child.upload(map[string]string{"kind": "photo", "child_id": itoa(petya.ID), "caption": "ДЗ по математике"}, pngBytes())
	if r.Status != 201 {
		t.Fatalf("upload: %d %s", r.Status, r.Body)
	}
	var photo struct {
		ID      int64  `json:"id"`
		ChildID *int64 `json:"child_id"`
		Width   int    `json:"width"`
	}
	r.decode(t, &photo)
	if *photo.ChildID != f.child || photo.Width != 30 {
		t.Fatalf("photo: %+v", photo)
	}
	got := child.must(200, "GET", "/api/files/"+itoa(photo.ID), nil)
	if _, _, err := image.Decode(bytes.NewReader(got.Body)); err != nil {
		t.Fatal("served file is not an image")
	}
	child.must(200, "GET", "/api/files/"+itoa(photo.ID)+"?thumb=1", nil)

	// Petya can't see Masha's photo, even by direct link.
	petyaC := e.client().login("petya", "5678")
	petyaC.must(404, "GET", "/api/files/"+itoa(photo.ID), nil)
	petyaC.must(404, "GET", "/api/children/"+itoa(f.child)+"/files", nil)
	// Anonymous: no.
	e.client().must(401, "GET", "/api/files/"+itoa(photo.ID), nil)

	if r := child.upload(map[string]string{"kind": "photo"}, []byte("not an image")); r.code() != "bad_image" {
		t.Fatalf("non-image: %s", r.Body)
	}
	// Avatar replaces the previous one.
	if r := child.upload(map[string]string{"kind": "avatar"}, pngBytes()); r.Status != 201 {
		t.Fatalf("avatar: %s", r.Body)
	}
	var me struct {
		User struct {
			Avatar *int64 `json:"avatar_file_id"`
		} `json:"user"`
	}
	child.must(200, "GET", "/api/auth/me", nil).decode(t, &me)
	if me.User.Avatar == nil {
		t.Fatal("avatar not set")
	}
	// A child can't set a parent's avatar.
	if r := child.upload(map[string]string{"kind": "avatar", "user_id": itoa(f.admin.User.ID)}, pngBytes()); r.Status != 403 {
		t.Fatalf("foreign avatar: %d", r.Status)
	}
	f.admin.must(204, "DELETE", "/api/files/"+itoa(photo.ID), nil)
	child.must(404, "GET", "/api/files/"+itoa(photo.ID), nil)
}
