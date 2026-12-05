package service

import (
	"math"
	"time"

	"example.com/app/internal/dto"
	"example.com/app/internal/model"
)

// toUserResponse 是「用户模型 → publicUser 对外形状」的唯一映射点。
// 登录响应、/api/auth/me、/api/auth/profile、账号列表都走这里，避免多处各写一份字段。
func toUserResponse(u *model.User) *dto.UserResponse {
	if u == nil {
		return nil
	}
	return &dto.UserResponse{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		Role:        u.Role,
		TeamID:      u.TeamID,
		Avatar:      derefStr(u.Avatar),
		AuthVersion: u.AuthVersion,

		OutboundEmail:     u.OutboundEmail,
		EmailSenderName:   u.EmailSenderName,
		EmailSignature:    derefStr(u.EmailSignature),
		SmtpHost:          u.SmtpHost,
		SmtpPort:          u.SmtpPort,
		SmtpSecure:        u.SmtpSecure,
		SmtpUser:          u.SmtpUser,
		HasSmtpPassword:   u.SmtpPassword != nil && *u.SmtpPassword != "",
		ImapHost:          u.ImapHost,
		ImapPort:          u.ImapPort,
		ImapSecure:        u.ImapSecure,
		ImapUser:          u.ImapUser,
		HasImapPassword:   u.ImapPassword != nil && *u.ImapPassword != "",
		DkimDomain:        u.DkimDomain,
		DkimSelector:      u.DkimSelector,
		HasDkimPrivateKey: u.DkimPrivateKey != nil && *u.DkimPrivateKey != "",

		InboundSyncEnabled:    u.InboundSyncEnabled,
		LastInboundSyncAt:     formatTimePtr(u.LastInboundSyncAt),
		LastInboundSyncStatus: u.LastInboundSyncStatus,
		LastInboundSyncError:  derefStr(u.LastInboundSyncError),

		LastDevelopmentEmailAt:      formatTimePtr(u.LastDevelopmentEmailAt),
		LastDevelopmentEmailTo:      u.LastDevelopmentEmailTo,
		LastDevelopmentEmailSubject: u.LastDevelopmentEmailSubject,

		Theme: u.Theme,
	}
}

// toAccountUser 在 publicUser 之上补 status / expiresAt / expired / daysLeft。
func toAccountUser(u *model.User, now time.Time) dto.AccountUser {
	acct := dto.AccountUser{
		UserResponse: *toUserResponse(u),
		Status:       u.Status,
		ExpiresAt:    formatTimePtr(u.ExpiresAt),
		Expired:      u.IsExpired(now),
	}
	if u.ExpiresAt != nil {
		days := int(math.Ceil(u.ExpiresAt.Sub(now).Hours() / 24))
		acct.DaysLeft = &days
	}
	return acct
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// formatTimePtr 把可空时间转成 RFC3339 字符串指针，nil 保持 nil。
func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}
