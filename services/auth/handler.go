package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"turfzone-backend/internal/mailer"
	"turfzone-backend/models"
	"turfzone-backend/utils"

	"github.com/google/uuid"
	"github.com/wneessen/go-mail"
	"gorm.io/gorm"
)

// Handler handles authentication-related HTTP requests.
type Handler struct {
	DB     *gorm.DB     // database connection used by all auth handlers.
	Mailer *mail.Client // optional mailer instance (falls back to mailer.NewFromEnv if nil).
}

// RegisterRequest defines the expected payload for user registration.
type RegisterRequest struct {
	Email    string          `json:"email"`
	Password string          `json:"password"`
	Role     models.UserRole `json:"role"`
}

// LoginRequest defines the expected payload for user login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ForgotPasswordRequest defines the expected payload for initiating a password reset.
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ResetPasswordRequest defines the expected payload for resetting a password.
type ResetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// Response represents the data payload returned on successful authentication.
type Response struct {
	User  models.User `json:"user"`
	Token string      `json:"token,omitempty"`
}

// Register handles user registration requests.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.RespondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	password := req.Password

	if email == "" || password == "" {
		utils.RespondError(w, http.StatusBadRequest, "Email and password are required")
		return
	}

	if h.DB != nil {
		var existingUser models.User
		if err := h.DB.Where("email = ?", email).First(&existingUser).Error; err == nil {
			utils.RespondError(w, http.StatusConflict, "User with this email already exists")
			return
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			utils.RespondError(w, http.StatusInternalServerError, "Database error checking existing user")
			return
		}
	}

	hashedPassword, err := utils.HashPassword(password)
	if err != nil {
		utils.RespondError(w, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	now := time.Now().UTC()
	user := models.User{
		ID:        uuid.New(),
		Email:     email,
		Password:  hashedPassword,
		Role:      models.RoleUser,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if h.DB != nil {
		if err := h.DB.Create(&user).Error; err != nil {
			utils.RespondError(w, http.StatusInternalServerError, "Failed to create user")
			return
		}
	}

	token, err := utils.GenerateJWT(user.ID.String())
	if err != nil {
		utils.RespondError(w, http.StatusInternalServerError, "Failed to generate authentication token")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(24 * time.Hour),
	})

	utils.RespondSuccess(w, http.StatusCreated, "User registered successfully", Response{
		User:  user,
		Token: token,
	})
}

// Login handles user login requests.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.RespondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	email := strings.TrimSpace(strings.ToLower(req.Email))
	password := req.Password

	if email == "" || password == "" {
		utils.RespondError(w, http.StatusBadRequest, "Email and password are required")
		return
	}

	if h.DB == nil {
		utils.RespondError(w, http.StatusInternalServerError, "Database connection unavailable")
		return
	}

	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.RespondError(w, http.StatusUnauthorized, "Invalid email or password")
			return
		}
		utils.RespondError(w, http.StatusInternalServerError, "Database error")
		return
	}

	if !utils.CheckPasswordHash(password, user.Password) {
		utils.RespondError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	now := time.Now().UTC()
	user.LastLogin = &now
	_ = h.DB.Model(&user).Update("last_login", now)

	token, err := utils.GenerateJWT(user.ID.String())
	if err != nil {
		utils.RespondError(w, http.StatusInternalServerError, "Failed to generate authentication token")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(24 * time.Hour),
	})

	utils.RespondSuccess(w, http.StatusOK, "Login successful", Response{
		User:  user,
		Token: token,
	})
}

// Logout handles user logout requests by clearing the auth token cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.RespondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})

	utils.RespondSuccess(w, http.StatusOK, "Logout successful", nil)
}

// ForgotPassword handles initiating the password reset process by generating a token and sending an email.

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	// Only allow POST requests.
	if r.Method != http.MethodPost {
		utils.RespondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Decode the incoming JSON request.
	var req ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Normalize the email address.
	email := strings.TrimSpace(strings.ToLower(req.Email))

	if email == "" {
		utils.RespondError(w, http.StatusBadRequest, "Email is required")
		return
	}

	if !strings.Contains(email, "@") {
		utils.RespondError(w, http.StatusBadRequest, "Invalid email address")
		return
	}

	// Check database availability.
	if h.DB != nil {
		var user models.User

		// Find the user by email.
		if err := h.DB.Where("email = ?", email).First(&user).Error; err == nil {

			// Generate a cryptographically secure raw token.
			tokenBytes := make([]byte, 32)
			if _, err := rand.Read(tokenBytes); err != nil {
				utils.RespondError(w, http.StatusInternalServerError, "Failed to generate reset token")
				return
			}

			// Convert the raw token to a hexadecimal string.
			rawToken := hex.EncodeToString(tokenBytes)

			// Hash the raw token using SHA-256.
			hashedToken := sha256.Sum256([]byte(rawToken))
			token := hex.EncodeToString(hashedToken[:])

			// Set token expiration to 15 minutes.
			expiry := time.Now().UTC().Add(15 * time.Minute)

			// Store the hashed token and its expiry in the database.
			if err := h.DB.Model(&user).Updates(map[string]any{
				"reset_password_token":  token,
				"reset_password_expiry": expiry,
				"updated_at":            time.Now().UTC(),
			}).Error; err != nil {
				utils.RespondError(w, http.StatusInternalServerError, "Database error")
				return
			}

			// Get the configured mail client.
			m := h.Mailer

			// Initialize the mail client if one wasn't provided.
			if m == nil {
				m, _ = mailer.Mailer()
			}

			if m != nil {
				// Construct the reset password URL.
				frontendURL := os.Getenv("FRONTEND_URL")
				resetURL := frontendURL + "/reset-password?token=" + rawToken

				// Send the password reset email.
				if err := mailer.SendResetPasswordEmail(
					r.Context(),
					m,
					user.Email,
					resetURL,
				); err != nil {
					// Log the email delivery error.
					log.Printf("Failed to send password reset email: %v", err)
				}
			}

		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			utils.RespondError(w, http.StatusInternalServerError, "Database error checking user")
			return
		}
	}

	// Return a generic response whether or not the email exists.
	utils.RespondSuccess(
		w,
		http.StatusOK,
		"If an account with that email exists, a password reset link has been sent",
		nil,
	)
}

// ResetPassword handles resetting a user's password given a valid reset token and a new password.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.RespondError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	token := strings.TrimSpace(req.Token)
	password := req.Password

	if token == "" {
		utils.RespondError(w, http.StatusBadRequest, "Reset token is required")
		return
	}

	if password == "" {
		utils.RespondError(w, http.StatusBadRequest, "Password is required")
		return
	}

	if len(password) < 6 {
		utils.RespondError(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}

	if h.DB == nil {
		utils.RespondError(w, http.StatusInternalServerError, "Database connection unavailable")
		return
	}

	var user models.User
	now := time.Now().UTC()
	if err := h.DB.Where("reset_password_token = ? AND reset_password_expiry > ?", token, now).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.RespondError(w, http.StatusBadRequest, "Invalid or expired reset token")
			return
		}
		utils.RespondError(w, http.StatusInternalServerError, "Database error")
		return
	}

	hashedPassword, err := utils.HashPassword(password)
	if err != nil {
		utils.RespondError(w, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	if err := h.DB.Model(&user).Updates(map[string]any{
		"password":              hashedPassword,
		"reset_password_token":  "",
		"reset_password_expiry": nil,
		"updated_at":            time.Now().UTC(),
	}).Error; err != nil {
		utils.RespondError(w, http.StatusInternalServerError, "Failed to reset password")
		return
	}

	utils.RespondSuccess(w, http.StatusOK, "Password has been successfully reset", nil)
}
