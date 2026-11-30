package models

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mochammadbagas/mmdbconnect-go-service/internal/utils"
)

func TestRegisterInputValidation(t *testing.T) {
	// All fields empty
	input := RegisterInput{}
	err := input.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	var valErr utils.ValidationErrors
	if !errors.As(err, &valErr) {
		t.Fatalf("expected error to be utils.ValidationErrors, got %T", err)
	}

	// Should contain username, email, password, full_name errors
	if f, ok := valErr["username"]; !ok || f.Code != utils.ErrCodeRequired {
		t.Errorf("expected username required error, got %+v", f)
	}
	if f, ok := valErr["email"]; !ok || f.Code != utils.ErrCodeRequired {
		t.Errorf("expected email required error, got %+v", f)
	}
	if f, ok := valErr["password"]; !ok || f.Code != utils.ErrCodeRequired {
		t.Errorf("expected password required error, got %+v", f)
	}
	if f, ok := valErr["full_name"]; !ok || f.Code != utils.ErrCodeRequired {
		t.Errorf("expected full_name required error, got %+v", f)
	}

	// Email without TLD should fail
	invalidEmail := RegisterInput{
		Username: "user123",
		Email:    "user@domain",
		Password: "password123",
		FullName: "User Name",
	}
	if err := invalidEmail.Validate(); err == nil {
		t.Fatal("expected error for email without TLD, got nil")
	} else if errors.As(err, &valErr) && valErr["email"].Code != utils.ErrCodeInvalidEmail {
		t.Errorf("expected INVALID_EMAIL code, got %s", valErr["email"].Code)
	}

	// Reserved username should fail
	reservedUser := RegisterInput{
		Username: "admin",
		Email:    "valid@example.com",
		Password: "password123",
		FullName: "Admin Person",
	}
	if err := reservedUser.Validate(); err == nil {
		t.Fatal("expected error for reserved username, got nil")
	} else if errors.As(err, &valErr) && valErr["username"].Code != utils.ErrCodeReserved {
		t.Errorf("expected RESERVED code, got %s", valErr["username"].Code)
	}

	// Password exceeding 128 characters should fail
	longPassword := RegisterInput{
		Username: "valid_user",
		Email:    "valid@example.com",
		Password: string(make([]byte, 129)),
		FullName: "Valid User",
	}
	if err := longPassword.Validate(); err == nil {
		t.Fatal("expected error for password exceeding 128 chars, got nil")
	} else if errors.As(err, &valErr) && valErr["password"].Code != utils.ErrCodeTooLong {
		t.Errorf("expected TOO_LONG code, got %s", valErr["password"].Code)
	}

	// Valid input
	validInput := RegisterInput{
		Username: "valid_user123",
		Email:    "test@example.com",
		Password: "strongpassword123",
		FullName: "Valid User",
	}
	if err := validInput.Validate(); err != nil {
		t.Fatalf("expected valid input to pass, got: %v", err)
	}
}

func TestLoginInputValidation(t *testing.T) {
	input := LoginInput{}
	err := input.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	var valErr utils.ValidationErrors
	if !errors.As(err, &valErr) {
		t.Fatalf("expected error to be utils.ValidationErrors, got %T", err)
	}

	if _, ok := valErr["email"]; !ok {
		t.Error("expected email error")
	}
	if _, ok := valErr["password"]; !ok {
		t.Error("expected password error")
	}
}

func TestChangePasswordInputValidation(t *testing.T) {
	// Empty old password and short new password
	input := ChangePasswordInput{
		OldPassword: "",
		NewPassword: "short",
	}
	err := input.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	var valErr utils.ValidationErrors
	if !errors.As(err, &valErr) {
		t.Fatalf("expected error to be utils.ValidationErrors, got %T", err)
	}

	if _, ok := valErr["old_password"]; !ok {
		t.Error("expected old_password error")
	}
	if _, ok := valErr["new_password"]; !ok {
		t.Error("expected new_password error")
	}

	// Same password
	sameInput := ChangePasswordInput{
		OldPassword: "oldpassword123",
		NewPassword: "oldpassword123",
	}
	err = sameInput.Validate()
	if err == nil {
		t.Fatal("expected error for identical password")
	}
	if !errors.As(err, &valErr) || valErr["new_password"].Code != utils.ErrCodeInvalidValue {
		t.Errorf("expected new_password error code %s for identical passwords, got %v", utils.ErrCodeInvalidValue, valErr)
	}
}

func TestCreateArticleInputValidation(t *testing.T) {
	input := CreateArticleInput{}
	err := input.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	var valErr utils.ValidationErrors
	if !errors.As(err, &valErr) {
		t.Fatalf("expected error to be utils.ValidationErrors, got %T", err)
	}

	if _, ok := valErr["title"]; !ok {
		t.Error("expected title error")
	}
	if _, ok := valErr["content"]; !ok {
		t.Error("expected content error")
	}

	// Valid input
	valid := CreateArticleInput{
		Title:   "Valid Title",
		Content: "<h1>Valid content HTML here</h1>",
		Tags:    []string{"golang", "api"},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid article input to pass, got %v", err)
	}
	if valid.Status != StatusDraft {
		t.Errorf("expected default status to be draft, got %s", valid.Status)
	}

	// Tag name exceeds 100 chars
	tooLongTag := CreateArticleInput{
		Title:   "Valid Title",
		Content: "<h1>Content</h1>",
		Tags:    []string{string(make([]byte, 101))},
	}
	if err := tooLongTag.Validate(); err == nil {
		t.Fatal("expected error for tag exceeding 100 chars, got nil")
	} else if errors.As(err, &valErr) && valErr["tags"].Code != utils.ErrCodeTooLong {
		t.Errorf("expected TOO_LONG code for tags, got %s", valErr["tags"].Code)
	}

	// More than 50 tags
	tooManyTags := make([]string, 51)
	for i := range tooManyTags {
		tooManyTags[i] = "tag"
	}
	tooManyTagsInput := CreateArticleInput{
		Title:   "Valid Title",
		Content: "<h1>Content</h1>",
		Tags:    tooManyTags,
	}
	if err := tooManyTagsInput.Validate(); err == nil {
		t.Fatal("expected error for more than 50 tags, got nil")
	} else if errors.As(err, &valErr) && valErr["tags"].Code != utils.ErrCodeTooLong {
		t.Errorf("expected TOO_LONG code for >50 tags, got %s", valErr["tags"].Code)
	}
}

func TestCreateRoleInputValidation(t *testing.T) {
	input := CreateRoleInput{}
	err := input.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	var valErr utils.ValidationErrors
	if !errors.As(err, &valErr) {
		t.Fatalf("expected error to be utils.ValidationErrors, got %T", err)
	}

	if _, ok := valErr["name"]; !ok {
		t.Error("expected name error")
	}
	if _, ok := valErr["display_name"]; !ok {
		t.Error("expected display_name error")
	}

	// Invalid permission format
	invalidPermInput := CreateRoleInput{
		Name:        "editor",
		DisplayName: "Editor",
		Permissions: []string{"invalid permission name with spaces"},
	}
	err = invalidPermInput.Validate()
	if err == nil {
		t.Fatal("expected validation error for invalid permission name, got nil")
	}

	// Valid permission formats (both ULID and resource.action)
	validPermInput := CreateRoleInput{
		Name:        "editor",
		DisplayName: "Editor",
		Permissions: []string{"articles.read", "01ARZ3NDEKTSV4RRFFQ69G5FAV"},
	}
	if err := validPermInput.Validate(); err != nil {
		t.Fatalf("expected valid role input, got error: %v", err)
	}
}

func TestArticleCategoryInputValidation(t *testing.T) {
	empty := ArticleCategoryInput{}
	if err := empty.Validate(); err == nil {
		t.Fatal("expected error for empty ArticleCategoryInput")
	}

	invalidSlug := ArticleCategoryInput{
		Name: "Tech Category",
		Slug: "Invalid Slug With Spaces",
	}
	if err := invalidSlug.Validate(); err == nil {
		t.Fatal("expected error for invalid slug")
	}

	valid := ArticleCategoryInput{
		Name: "Tech Category",
		Slug: "tech-category",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid ArticleCategoryInput to pass, got %v", err)
	}
}

func TestArticleTagInputValidation(t *testing.T) {
	empty := ArticleTagInput{}
	if err := empty.Validate(); err == nil {
		t.Fatal("expected error for empty ArticleTagInput")
	}

	invalidSlug := ArticleTagInput{
		Name: "Go",
		Slug: "Invalid Tag Slug",
	}
	if err := invalidSlug.Validate(); err == nil {
		t.Fatal("expected error for invalid tag slug")
	}

	valid := ArticleTagInput{
		Name: "Go",
		Slug: "go",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid ArticleTagInput to pass, got %v", err)
	}
}

func TestUpdateProfileInputValidation(t *testing.T) {
	empty := UpdateProfileInput{}
	if err := empty.Validate(); err == nil {
		t.Fatal("expected error for empty full_name")
	}

	valid := UpdateProfileInput{
		FullName: "John Doe",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid UpdateProfileInput to pass, got %v", err)
	}
}

func TestArticle_ULIDsTagsAndUTF8SEOMetadata(t *testing.T) {
	badULID := "not-a-ulid"
	badArt := CreateArticleInput{
		Title:           "Valid Title",
		Content:         "<p>Body</p>",
		FeaturedImageID: &badULID,
	}
	if err := badArt.Validate(); err == nil {
		t.Fatal("expected error for invalid featured_image_id ULID")
	}

	oneCharTag := CreateArticleInput{
		Title:   "Valid Title",
		Content: "<p>Body</p>",
		Tags:    []string{"x"},
	}
	if err := oneCharTag.Validate(); err == nil {
		t.Fatal("expected error for 1-char tag name")
	}

	// Multi-byte UTF-8 SEO description truncation must stay valid UTF-8 (AUD-10d)
	multiByte := strings.Repeat("あ", 170)
	art := &Article{
		Title:   "UTF8 Test",
		Content: "<p>" + multiByte + "</p>",
	}
	art.ComputeSEOMetadata()
	if !utf8.ValidString(art.SEODescription) {
		t.Fatalf("expected valid UTF-8 in truncated SEODescription")
	}
	if len([]rune(art.SEODescription)) != 160 {
		t.Fatalf("expected 160 runes in SEODescription, got %d", len([]rune(art.SEODescription)))
	}
}

func TestAnalyticsEventInput_MaxLengths(t *testing.T) {
	tooLongEvent := AnalyticsEventInput{
		EventID:   strings.Repeat("e", 101),
		SessionID: "sess-1",
		EventType: EventTypeView,
	}
	if err := tooLongEvent.Validate(); err == nil {
		t.Fatal("expected error for event_id > 100 chars")
	}

	tooLongSession := AnalyticsEventInput{
		EventID:   "evt-1",
		SessionID: strings.Repeat("s", 65),
		EventType: EventTypeView,
	}
	if err := tooLongSession.Validate(); err == nil {
		t.Fatal("expected error for session_id > 64 chars")
	}

	valid := AnalyticsEventInput{
		EventID:   strings.Repeat("e", 100),
		SessionID: strings.Repeat("s", 64),
		EventType: EventTypeView,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected max-length boundary input to pass, got %v", err)
	}
}
