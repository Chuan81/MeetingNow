package api

import (
	"database/sql"
	"gorm.io/gorm"
	"net/http"
	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type RegisterReq struct {
	Username string `json:"username" binding:"required,max=50"`
	Password string `json:"password" binding:"required,min=6"`
	Email    string `json:"email" binding:"required,email,max=100"`
}

type LoginReq struct {
	Username string `json:"username" binding:"required,max=50"`
	Password string `json:"password" binding:"required"`
}

func Register(c *gin.Context) {
	var req RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	// Check if username or email exists
	var count int64
	repository.DB.Model(&models.User{}).Where("username = ? OR email = ?", req.Username, req.Email).Count(&count)
	if count > 0 {
		utils.Error(c, http.StatusBadRequest, "用户名或邮箱已被注册")
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to hash password")
		return
	}

	user := models.User{
		Username: req.Username,
		Password: string(hashedPassword),
		Email:    req.Email,
		Role:     "employee", // Default role
	}

	// Serialize the first-user decision with insertion, including across server instances.
	err = repository.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var first []uint
		if err := tx.Model(&models.User{}).Order("id").Limit(1).Pluck("id", &first).Error; err != nil {
			return err
		}
		if len(first) == 0 {
			user.Role = "admin"
		}
		return tx.Create(&user).Error
	}, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "注册失败，请稍后再试")
		return
	}
	utils.Success(c, user)
}

func Login(c *gin.Context) {
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	var user models.User
	if err := repository.DB.Where("username = ?", req.Username).First(&user).Error; err != nil {
		utils.Error(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		utils.Error(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	token, err := utils.GenerateToken(user.ID, user.Username, user.Role)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	utils.Success(c, gin.H{
		"token": token,
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		},
	})
}

func GetCurrentUser(c *gin.Context) {
	userID, _ := c.Get("userID")
	var user models.User
	if err := repository.DB.First(&user, userID).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "User not found")
		return
	}
	utils.Success(c, user)
}
