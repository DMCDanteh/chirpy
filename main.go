package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/DMCDanteh/chirpy/internal/auth"
	"github.com/DMCDanteh/chirpy/internal/database"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	queries        *database.Queries
	platform       string
	jwtSecret      string
	polkaKey       string
}

type User struct {
	ID           uuid.UUID `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Email        string    `json:"email"`
	Token        string    `json:"token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	IsChirpyRed  bool      `json:"is_chirpy_red"`
}

type Chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	message := fmt.Sprintf(`
<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
	</html>`, cfg.fileserverHits.Load())
	w.Write([]byte(message))
}

func (cfg *apiConfig) handlerMetricsReset(w http.ResponseWriter, r *http.Request) {
	if cfg.platform != "dev" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	err := cfg.queries.DeleteUsers(r.Context())
	if err != nil {
		log.Printf("Error deleting users: %s", err)
		w.WriteHeader(500)
		return
	}
	cfg.fileserverHits.Store(0)
}

func (cfg *apiConfig) handlerCreateChirp(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Failed obtaining token %v", err)
		w.WriteHeader(401)
		return
	}
	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		log.Printf("Token validation failed: %v", err)
		w.WriteHeader(401)
		return
	}
	type parameters struct {
		Message string `json:"body"`
	}
	decoder := json.NewDecoder(r.Body)
	params := parameters{}
	if err := decoder.Decode(&params); err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(500)
		return
	}
	if len(params.Message) > 140 {
		type errorMessage struct {
			Message string `json:"error"`
		}
		resp := errorMessage{
			Message: "Chirp is too long",
		}
		data, err := json.Marshal(resp)
		if err != nil {
			log.Printf("Error marshalling JSON: %s", err)
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		w.Write(data)
		return
	}
	words := strings.Split(params.Message, " ")
	cleanedWords := []string{}
	for _, word := range words {
		lowerCaseWord := strings.ToLower(word)
		switch lowerCaseWord {
		case "kerfuffle":
			cleanedWords = append(cleanedWords, "****")
		case "sharbert":
			cleanedWords = append(cleanedWords, "****")
		case "fornax":
			cleanedWords = append(cleanedWords, "****")
		default:
			cleanedWords = append(cleanedWords, word)
		}
	}
	cleanMessage := strings.Join(cleanedWords, " ")

	chirpParams := database.CreateChirpParams{
		Body:   cleanMessage,
		UserID: userID,
	}
	chirp, err := cfg.queries.CreateChirp(r.Context(), chirpParams)
	if err != nil {
		log.Printf("Error creating chirp: %s", err)
		w.WriteHeader(500)
		return
	}
	resp := Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error marshalling data %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	w.Write(data)
}

func (cfg *apiConfig) handlerGetAllChirps(w http.ResponseWriter, r *http.Request) {
	authorID := r.URL.Query().Get("author_id")
	chirps := []database.Chirp{}
	var err error
	if authorID == "" {
		chirps, err = cfg.queries.GetAllChirps(r.Context())
		if err != nil {
			log.Printf("Error getting chirps %s", err)
			w.WriteHeader(500)
			return
		}
	} else {
		id, err := uuid.Parse(authorID)
		if err != nil {
			log.Printf("Failed obtaining authorID: %v", err)
			w.WriteHeader(400)
			return
		}
		chirps, err = cfg.queries.GetChirpsByAuthor(r.Context(), id)
		if err != nil {
			log.Printf("Failed obtaining Chirps by Author: %v", err)
			w.WriteHeader(500)
			return
		}
	}
	sortOrder := r.URL.Query().Get("sort")
	if sortOrder == "desc" {
		sort.Slice(chirps, func(i, j int) bool {
			return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
		})
	}
	resps := []Chirp{}
	for _, chirp := range chirps {
		resp := Chirp{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		}
		resps = append(resps, resp)
	}
	data, err := json.Marshal(resps)
	if err != nil {
		log.Printf("Error marshalling data %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (cfg *apiConfig) handleGetChirp(w http.ResponseWriter, r *http.Request) {
	chirpID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		log.Printf("Error getting id %s", err)
		w.WriteHeader(404)
		return
	}
	chirp, err := cfg.queries.GetChirp(r.Context(), chirpID)
	if err != nil {
		log.Printf("Error getting chirp %s", err)
		w.WriteHeader(404)
		return
	}
	resp := Chirp{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error marshalling data %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (cfg *apiConfig) handlerCreateUser(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&params); err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(500)
		return
	}
	hashedPassword, err := auth.HashPassword(params.Password)
	if err != nil {
		log.Printf("Error hashing password %s", err)
		w.WriteHeader(500)
		return
	}
	userParams := database.CreateUserParams{
		Email:          params.Email,
		HashedPassword: hashedPassword,
	}
	user, err := cfg.queries.CreateUser(r.Context(), userParams)
	if err != nil {
		log.Printf("Error creating user: %s", err)
		w.WriteHeader(500)
		return
	}
	resp := User{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error marshalling data: %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	w.Write(data)
}

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&params); err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(500)
		return
	}
	user, err := cfg.queries.GetUserByEmail(r.Context(), params.Email)
	if err != nil {
		type errorMessage struct {
			Message string `json:"error"`
		}
		resp := errorMessage{
			Message: "Incorrect email or password",
		}
		data, err := json.Marshal(resp)
		if err != nil {
			log.Printf("Error marshalling JSON: %s", err)
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		w.Write(data)
		return
	}
	matches, err := auth.CheckPasswordHash(params.Password, user.HashedPassword)
	if err != nil || !matches {
		type errorMessage struct {
			Message string `json:"error"`
		}
		resp := errorMessage{
			Message: "Incorrect email or password",
		}
		data, err := json.Marshal(resp)
		if err != nil {
			log.Printf("Error marshalling JSON: %s", err)
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		w.Write(data)
		return
	}
	expiresIn := (1 * time.Hour)
	token, err := auth.MakeJWT(user.ID, cfg.jwtSecret, expiresIn)
	if err != nil {
		log.Printf("Failed obtaining token: %v", err)
		w.WriteHeader(500)
		return
	}
	refreshToken := auth.MakeRefreshToken()
	tokenParams := database.CreateRefreshTokenParams{
		Token:     refreshToken,
		UserID:    user.ID,
		ExpiresAt: time.Now().UTC().AddDate(0, 0, 60),
	}
	_, err = cfg.queries.CreateRefreshToken(r.Context(), tokenParams)
	if err != nil {
		log.Printf("Failed creating Refresh Token: %v", err)
		w.WriteHeader(500)
		return
	}
	resp := User{
		ID:           user.ID,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
		Email:        user.Email,
		Token:        token,
		RefreshToken: refreshToken,
		IsChirpyRed:  user.IsChirpyRed,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error Marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	w.Write(data)
}

func (cfg *apiConfig) handlerRefresh(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Failed getting Bearer Token: %v", err)
		w.WriteHeader(401)
		return
	}
	user, err := cfg.queries.GetUserFromRefreshToken(r.Context(), token)
	if err != nil {
		log.Printf("Failed obtaining user: %v", err)
		w.WriteHeader(401)
		return
	}
	accessToken, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Hour)
	if err != nil {
		log.Printf("Failed obtaining access token: %v", err)
		w.WriteHeader(500)
		return
	}
	type response struct {
		Token string `json:"token"`
	}
	resp := response{
		Token: accessToken,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Failed marshalling json: %v", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	w.Write(data)
}

func (cfg *apiConfig) handlerRevoke(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Failed getting Bearer Token: %v", err)
		w.WriteHeader(401)
		return
	}
	err = cfg.queries.RevokeRefreshToken(r.Context(), token)
	if err != nil {
		log.Printf("Failed revoking token: %s", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) handlerUpdateUser(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Failed getting Bearer Token: %v", err)
		w.WriteHeader(401)
		return
	}
	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		log.Printf("Failed validating JWT: %v", err)
		w.WriteHeader(401)
		return
	}
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&params); err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(500)
		return
	}
	hashedPassword, err := auth.HashPassword(params.Password)
	if err != nil {
		log.Printf("Error hashing password %s", err)
		w.WriteHeader(500)
		return
	}
	updateUserParams := database.UpdateUserParams{
		Email:          params.Email,
		HashedPassword: hashedPassword,
		ID:             userID,
	}
	user, err := cfg.queries.UpdateUser(r.Context(), updateUserParams)
	if err != nil {
		log.Printf("Failed to update user: %v", err)
		w.WriteHeader(500)
		return
	}
	resp := User{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Error marshalling data: %s", err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	w.Write(data)
}

func (cfg *apiConfig) handlerDeleteChirp(w http.ResponseWriter, r *http.Request) {
	token, err := auth.GetBearerToken(r.Header)
	if err != nil {
		log.Printf("Failed obtaining token: %v", err)
		w.WriteHeader(401)
		return
	}
	userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		log.Printf("Failed validating JWT: %v", err)
		w.WriteHeader(401)
		return
	}
	chirpID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		log.Printf("Failed obtaining Chirp ID: %v", err)
		w.WriteHeader(404)
		return
	}
	chirp, err := cfg.queries.GetChirp(r.Context(), chirpID)
	if err != nil {
		log.Printf("Failed getting Chirp: %v", err)
		w.WriteHeader(404)
		return
	}
	if userID != chirp.UserID {
		log.Printf("Not authorized to delete chirp")
		w.WriteHeader(403)
		return
	}
	err = cfg.queries.DeleteChirp(r.Context(), chirpID)
	if err != nil {
		log.Printf("Failed deleting chirp: %v", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

func (cfg *apiConfig) handlerPolkaWebhook(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Event string `json:"event"`
		Data  struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"data"`
	}
	apiKey, err := auth.GetAPIKey(r.Header)
	if err != nil {
		log.Printf("Failed obtaining APIKey: %v", err)
		w.WriteHeader(401)
		return
	}
	if apiKey != cfg.polkaKey {
		log.Printf("APIKey unauthorized")
		w.WriteHeader(401)
		return
	}
	params := parameters{}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&params); err != nil {
		log.Printf("Error decoding parameters: %s", err)
		w.WriteHeader(500)
		return
	}
	if params.Event != "user.upgraded" {
		log.Printf("Event mismatch")
		w.WriteHeader(204)
		return
	}
	_, err = cfg.queries.UpgradeUserToChirpyRed(r.Context(), params.Data.UserID)
	if err != nil {
		log.Printf("Upgrading user to Chirpy Red failed: %v", err)
		w.WriteHeader(404)
		return
	}
	w.WriteHeader(204)
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file:", err)
	}
	platform := os.Getenv("PLATFORM")
	dbURL := os.Getenv("DB_URL")
	jwtSecret := os.Getenv("JWT_SECRET")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Error opening the database:", err)
	}
	dbQueries := database.New(db)
	polkaKey := os.Getenv("POLKA_KEY")
	cfg := apiConfig{
		queries:   dbQueries,
		platform:  platform,
		jwtSecret: jwtSecret,
		polkaKey:  polkaKey,
	}
	mux := http.NewServeMux()
	server := http.Server{
		Handler: mux,
		Addr:    ":8080",
	}
	mux.Handle("/app/", cfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir(".")))))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	mux.HandleFunc("GET /admin/metrics", cfg.handlerMetrics)
	mux.HandleFunc("POST /admin/reset", cfg.handlerMetricsReset)
	mux.HandleFunc("POST /api/chirps", cfg.handlerCreateChirp)
	mux.HandleFunc("POST /api/users", cfg.handlerCreateUser)
	mux.HandleFunc("GET /api/chirps", cfg.handlerGetAllChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", cfg.handleGetChirp)
	mux.HandleFunc("POST /api/login", cfg.handlerLogin)
	mux.HandleFunc("POST /api/refresh", cfg.handlerRefresh)
	mux.HandleFunc("POST /api/revoke", cfg.handlerRevoke)
	mux.HandleFunc("PUT /api/users", cfg.handlerUpdateUser)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", cfg.handlerDeleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", cfg.handlerPolkaWebhook)
	server.ListenAndServe()
}
