//go:build unit

package service

import (
	"context"
	"mime"
	"net/mail"
	"strings"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestAdminSendUserEmail(t *testing.T) {
	ctx := context.Background()
	settings := newNotificationEmailMemorySettingRepo()
	users := &userRepoStub{usersByID: map[int64]*User{17: {Email: "member@example.org"}}}
	svc := &adminServiceImpl{userRepo: users, emailService: NewEmailService(settings, nil)}

	require.ErrorIs(t, svc.SendUserEmail(ctx, 404, "Subject", "Body"), ErrUserNotFound)
	require.ErrorIs(t, svc.SendUserEmail(ctx, 17, "Subject", "Body"), ErrEmailNotConfigured)

	smtp := startNotificationEmailTestSMTPServer(t)
	require.NoError(t, settings.SetMultiple(ctx, smtp.settings()))
	for _, email := range []string{"", "not-an-address", "one@example.org, two@example.org", "user" + OIDCConnectSyntheticEmailDomain, "user@example.org\r\nCc: other@example.org"} {
		users.usersByID[18] = &User{Email: email}
		require.Equal(t, "USER_EMAIL_UNAVAILABLE", infraerrors.Reason(svc.SendUserEmail(ctx, 18, "Subject", "Body")))
	}
	for _, subject := range []string{" ", "Subject\r\nCc: other@example.org", "hello\x00", "left\u2028right", "left\u2029right", strings.Repeat("测", 201)} {
		require.Equal(t, "INVALID_EMAIL_SUBJECT", infraerrors.Reason(svc.SendUserEmail(ctx, 17, subject, "Body")))
	}
	for _, body := range []string{"\t\n", strings.Repeat("字", 10001)} {
		require.Equal(t, "INVALID_EMAIL_BODY", infraerrors.Reason(svc.SendUserEmail(ctx, 17, "Subject", body)))
	}
	require.Zero(t, smtp.messageCount())

	subject := strings.Repeat("邮", 200)
	body := "第一行\n  <b>literal</b>\n"
	require.NoError(t, svc.SendUserEmail(ctx, 17, subject, body))
	require.EqualValues(t, 1, smtp.messageCount())
	message, err := mail.ReadMessage(strings.NewReader(smtp.lastMessage()))
	require.NoError(t, err)
	to, err := mail.ParseAddress(message.Header.Get("To"))
	require.NoError(t, err)
	require.Equal(t, "member@example.org", to.Address)
	require.Equal(t, "text/plain; charset=UTF-8", message.Header.Get("Content-Type"))
	decodedSubject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	require.Equal(t, subject, decodedSubject)
	for _, line := range strings.Split(smtp.lastMessage(), "\r\n") {
		require.LessOrEqual(t, len(line), 998)
	}
	require.Equal(t, strings.ReplaceAll(body, "\n", "\r\n"), smtp.lastMessageBody(t))

	require.NoError(t, settings.Set(ctx, SettingKeySMTPFrom, "invalid-private-sender"))
	err = svc.SendUserEmail(ctx, 17, "Subject", "Body")
	require.Equal(t, "EMAIL_SEND_FAILED", infraerrors.Reason(err))
	require.NotContains(t, err.Error(), "invalid-private-sender")
	require.EqualValues(t, 1, smtp.messageCount())
}
