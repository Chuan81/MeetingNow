package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
)

// AuditTrail may run before authentication. Read the identity after c.Next.
func AuditTrail() gin.HandlerFunc {
	return func(c *gin.Context) {
		method, path := c.Request.Method, c.FullPath()
		switch method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			c.Next()
			return
		}
		if !strings.HasPrefix(path+"/", "/api/rooms/") && !strings.HasPrefix(path+"/", "/api/bookings/") {
			c.Next()
			return
		}
		// Never copy arbitrary URL segments or query strings into the log.
		if id, err := strconv.ParseUint(c.Param("id"), 10, 64); err == nil {
			path = strings.Replace(path, "/:id", "/"+strconv.FormatUint(id, 10), 1)
		}
		code := http.StatusInternalServerError
		defer func() {
			if uid := c.GetUint("userID"); uid != 0 {
				entry := models.AuditLog{
					UserID: uid, Username: c.GetString("username"),
					Method: method, Path: path, Code: code,
				}
				if err := repository.DB.Create(&entry).Error; err != nil {
					log.Printf("audit insert failed for user %d: %v", uid, err)
				}
			}
		}()
		c.Next()
		if value, exists := c.Get("businessCode"); exists {
			if businessCode, ok := value.(int); ok {
				code = businessCode
			}
		} else if c.Writer.Status() >= 400 {
			code = c.Writer.Status()
		}
	}
}

func ListAudit(c *gin.Context) {
	if c.GetUint("userID") == 0 {
		utils.Error(c, 401, "请先登录")
		return
	}
	if c.GetString("role") != "admin" {
		utils.Error(c, 403, "仅管理员可查看操作审计")
		return
	}

	page, err := strconv.ParseUint(c.DefaultQuery("page", "1"), 10, 24)
	size, sizeErr := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || page == 0 || sizeErr != nil || size < 1 || size > 100 {
		utils.Error(c, 400, "分页参数无效")
		return
	}
	q := repository.DB.Model(&models.AuditLog{})
	if username := strings.TrimSpace(c.Query("username")); username != "" {
		q = q.Where("username = ?", username)
	}
	if method := c.Query("method"); method != "" {
		q = q.Where("method = ?", method)
	}
	switch c.Query("resource") {
	case "rooms", "bookings":
		q = q.Where("path LIKE ?", "/api/"+c.Query("resource")+"%")
	case "":
	default:
		utils.Error(c, 400, "操作对象无效")
		return
	}
	switch c.Query("result") {
	case "success":
		q = q.Where("code = 0")
	case "failure":
		q = q.Where("code <> 0")
	case "":
	default:
		utils.Error(c, 400, "操作结果无效")
		return
	}

	var total int64
	var items []models.AuditLog
	if q.Count(&total).Error != nil || q.Order("id DESC").Offset((int(page)-1)*size).Limit(size).Find(&items).Error != nil {
		utils.Error(c, 500, "读取审计记录失败")
		return
	}
	utils.Success(c, gin.H{"items": items, "total": total, "page": page, "page_size": size})
}
