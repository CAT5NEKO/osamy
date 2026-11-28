package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/CAT5NEKO/osamy/internal/application"
	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/CAT5NEKO/osamy/internal/infrastructure"
	"github.com/CAT5NEKO/osamy/internal/interfaces"
	"github.com/go-redis/redis/v8"
)

func parseBoundedIntEnv(key string, defaultVal, minValue, maxValue int) int {
	rawValue := os.Getenv(key)
	if rawValue == "" {
		return defaultVal
	}
	val, err := strconv.Atoi(rawValue)
	if err != nil {
		log.Printf("%s is invalid; using default %d", key, defaultVal)
		return defaultVal
	}
	if val < minValue {
		log.Printf("%s is below minimum %d; using %d", key, minValue, minValue)
		return minValue
	}
	if val > maxValue {
		log.Printf("%s exceeds maximum %d; using %d", key, maxValue, maxValue)
		return maxValue
	}
	return val
}

func main() {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "localhost:34165"
	}

	scrapeTimeoutMs := parseBoundedIntEnv("SCRAPE_TIMEOUT_MS", 10000, 1000, 60000)
	maxConcurrency := parseBoundedIntEnv("MAX_CONCURRENCY", 16, 1, 128)
	perDomainMaxConcurrency := parseBoundedIntEnv("PER_DOMAIN_MAX_CONCURRENCY", 4, 1, 16)
	domainCooldownSeconds := parseBoundedIntEnv("DOMAIN_COOLDOWN_SECONDS", 30, 1, 600)
	perDomainMinIntervalMs := parseBoundedIntEnv("PER_DOMAIN_MIN_INTERVAL_MS", 1000, 0, 60000)
	cacheTtlSeconds := parseBoundedIntEnv("CACHE_TTL_SECONDS", 86400, 60, 604800)
	maxCacheEntries := parseBoundedIntEnv("MAX_CACHE_ENTRIES", 10000, 100, 1000000)
	maxDomainEntries := parseBoundedIntEnv("MAX_DOMAIN_ENTRIES", 10000, 100, 1000000)
	negativeCacheTtlSeconds := parseBoundedIntEnv("NEGATIVE_CACHE_TTL_SECONDS", 180, 1, 3600)
	maxNegativeCacheEntries := parseBoundedIntEnv("MAX_NEGATIVE_CACHE_ENTRIES", 10000, 100, 1000000)

	var cacheRepository domain.CacheRepository
	var inMemoryCache *infrastructure.InMemoryCacheRepository

	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisURL,
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       parseBoundedIntEnv("REDIS_DB", 0, 0, 15),
	})

	pingContext, cancelPing := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelPing()

	if pingError := redisClient.Ping(pingContext).Err(); pingError != nil {
		log.Printf("Redis connection failed, fallback to in-memory cache: %v", pingError)
		inMemoryCache = infrastructure.NewInMemoryCacheRepositoryWithLimit(time.Duration(cacheTtlSeconds)*time.Second, maxCacheEntries)
		cacheRepository = inMemoryCache
	} else {
		cacheRepository = infrastructure.NewRedisCacheRepository(redisClient, time.Duration(cacheTtlSeconds)*time.Second)
	}

	domainRateLimiter := infrastructure.NewDomainRateLimiterWithLimit(
		perDomainMaxConcurrency,
		time.Duration(domainCooldownSeconds)*time.Second,
		maxDomainEntries,
		time.Duration(perDomainMinIntervalMs)*time.Millisecond,
	)

	safeTransport := infrastructure.NewSafeHttpTransport()
	rateLimitAwareTransport := infrastructure.NewRateLimitAwareTransport(
		safeTransport,
		func(host string, cooldown time.Duration) {
			domainRateLimiter.ReportRateLimited(host, cooldown)
		},
	)

	httpClient := &http.Client{
		Timeout:       time.Duration(scrapeTimeoutMs) * time.Millisecond,
		Transport:     rateLimitAwareTransport,
		CheckRedirect: infrastructure.NewSafeRedirectPolicy(),
	}
	webFetcher := infrastructure.NewWebFetcher(httpClient)

	scrapers := []domain.ScraperDriver{
		infrastructure.NewYouTubeScraper(webFetcher),
		infrastructure.NewSpotifyScraper(webFetcher),
		infrastructure.NewTwitterScraper(webFetcher),
		infrastructure.NewNicoNicoScraper(webFetcher),
		infrastructure.NewBlueskyScraper(webFetcher),
		infrastructure.NewThreadsScraper(webFetcher),
		infrastructure.NewAmazonScraper(webFetcher),
		infrastructure.NewYodobashiScraper(webFetcher),
		infrastructure.NewNitoriScraper(webFetcher),
		infrastructure.NewWikipediaScraper(webFetcher),
		infrastructure.NewRedditScraper(webFetcher),
		infrastructure.NewGeneralScraper(webFetcher),
	}

	summaryService := application.NewSummaryApplicationServiceWithOptions(
		scrapers,
		cacheRepository,
		domainRateLimiter,
		application.SummaryServiceOptions{
			MaxConcurrency:          maxConcurrency,
			NegativeCacheTtl:        time.Duration(negativeCacheTtlSeconds) * time.Second,
			NegativeCacheMaxEntries: maxNegativeCacheEntries,
		},
	)
	summaryHandler := interfaces.NewSummaryHandler(summaryService)
	healthHandler := interfaces.NewHealthHandler()

	trustedProxies := strings.Split(os.Getenv("TRUSTED_PROXIES"), ",")
	rateLimiter := interfaces.NewRateLimiterWithTrustedProxies(600, 1*time.Minute, 100000, trustedProxies)

	mux := http.NewServeMux()
	mux.Handle("/", rateLimiter.Middleware(summaryHandler))
	mux.Handle("/health", healthHandler)

	host := os.Getenv("HOST")

	port := os.Getenv("PORT")
	if port == "" {
		port = "9550"
	}

	address := host + ":" + port
	pprofAddr := os.Getenv("PPROF_ADDR")
	pprofServer, startError := infrastructure.StartPprofServer(pprofAddr)
	if startError != nil {
		log.Printf("pprof server failed to start: %v", startError)
	}

	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadTimeout:       30 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 * 1024,
	}

	listener, listenError := net.Listen("tcp", address)
	if listenError != nil {
		log.Printf("Server failed to listen on %s: %v", address, listenError)
		return
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("Server starting on %s", address)
		if serveError := server.Serve(listener); serveError != nil && !errors.Is(serveError, http.ErrServerClosed) {
			log.Printf("Server failed: %v", serveError)
		}
	}()

	<-quit
	log.Printf("Shutting down server...")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if shutdownError := server.Shutdown(shutdownCtx); shutdownError != nil {
		log.Printf("Server shutdown error: %v", shutdownError)
	}

	if pprofServer != nil {
		_ = pprofServer.Close()
	}

	rateLimiter.Stop()
	domainRateLimiter.Stop()
	if inMemoryCache != nil {
		inMemoryCache.Stop()
	}
	_ = redisClient.Close()

	log.Printf("Server stopped")
}
