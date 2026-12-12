package main

import (
	"CompeManage_backend/config"
	"CompeManage_backend/database"
	"CompeManage_backend/datasource"
	"CompeManage_backend/logger"
	"CompeManage_backend/middleware"
	"CompeManage_backend/routes"
	"CompeManage_backend/utils"
	"context"
	"log"
	"net"
	"os"
	"time"

	"github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	start := time.Now()
	// 加载环境变量
	if err := godotenv.Load(); err != nil {
		log.Println("提示：未找到.env文件，将使用默认配置")
	}

	// 初始化配置
	config.Init()
	logger.SetupLogger()
	logger.Info("配置加载完成", "环境", config.GetEnvironment(), "耗时", time.Since(start).String())
	if len(os.Args) == 2 && os.Args[1] == "migrate-award-proof-url" {
		database.InitWithoutMigrate()
		if err := database.MigrateAwardProofURL(database.GetDB()); err != nil {
			log.Fatalf("迁移获奖证明链接字段失败：%v", err)
		}
		log.Println("已确认 awards.proof_url 为 TEXT")
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "migrate" {
		if err := database.Migrate(); err != nil {
			logger.Fatal("数据库迁移失败", "error", err)
		}
		return
	}
	// 连接数据库
	database.Init()
	stage := time.Now()
	if err := database.InitData(); err != nil {
		logger.Fatal("基础数据初始化失败", "error", err)
	}
	logger.Info("基础数据检查", "耗时", time.Since(stage).String())
	stage = time.Now()
	if err := database.InstallCacheInvalidationOutbox(database.GetDB()); err != nil {
		log.Fatalf("初始化缓存失效队列失败：%v", err)
	}
	logger.Info("缓存失效队列初始化完成", "耗时", time.Since(stage).String())
	go database.PrepareUserListIndexes(database.GetDB())
	middleware.InitRedis()
	defer middleware.CloseRedis()
	defer middleware.StartCacheInvalidationWorker(database.GetDB(), time.Second)()
	stage = time.Now()
	// 只关闭逐条路由输出，保留 Gin 的请求日志和调试警告。
	gin.DebugPrintRouteFunc = func(string, string, string, int) {}
	r := gin.Default()
	if config.GetEnvironment() != "prod" {
		pprof.Register(r)
	} else {
		log.Println("生产环境未注册 pprof 调试接口")
	}
	// 注册中间件（跨域优先）
	r.Use(middleware.CORS())

	// 注册路由
	routes.SetupRoutes(r)
	logger.Info("HTTP 路由注册完成", "数量", len(r.Routes()), "耗时", time.Since(stage).String())
	stage = time.Now()
	defer utils.StartCompStatusScheduler(5*time.Minute, func(ctx context.Context) {
		middleware.InvalidateCaches(ctx, middleware.CompetitionListCache, middleware.DashboardCache)
	})()
	datasource.StartScheduler(6 * time.Hour)      // 每6小时全量同步本科生数据
	datasource.StartStaffScheduler(6 * time.Hour) // 每6小时全量同步教职工数据
	// 研究生数据暂停同步(2026-09-12):如需恢复,取消下一行注释即可
	// datasource.StartPostgradScheduler(6 * time.Hour) // 每6小时全量同步研究生数据
	datasource.StartCollegeScheduler(6 * time.Hour)    // 每6小时全量同步组织机构数据
	datasource.StartDepartmentScheduler(6 * time.Hour) // 每6小时全量同步部门数据
	logger.Info("定时任务已启动", "耗时", time.Since(stage).String())
	port := config.GetString("server.port")
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		logger.Fatal("端口监听失败", "端口", port, "error", err)
	}
	logger.Info("HTTP 服务已监听", "地址", "http://localhost:"+port, "启动总耗时", time.Since(start).String())
	if err := r.RunListener(listener); err != nil {
		log.Fatalf("服务器启动失败：%v", err)
	}
}
