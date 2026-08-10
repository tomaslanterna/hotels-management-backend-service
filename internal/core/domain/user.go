package domain

type User struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	RoleTitle string `json:"roleTitle"`
	Cargo     string `json:"cargo"`
	AvatarURL string `json:"avatarUrl"`
	Area      string `json:"area"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type UpdateProfileRequest struct {
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

type CreateUserRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	RoleTitle string `json:"roleTitle,omitempty"`
	Cargo     string `json:"cargo,omitempty"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Area      string `json:"area,omitempty"`
}

type CreateUserResponse struct {
	Status  string `json:"status"`
	ID      string `json:"id"`
	Message string `json:"message"`
	User    User   `json:"user"`
}

type GenericResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

