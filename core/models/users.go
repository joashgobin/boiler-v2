package models

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/gofiber/fiber/v3/middleware/csrf"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/joashgobin/boiler-v2/helpers"
	"golang.org/x/crypto/bcrypt"
)

type UserManagerInterface interface {
	Create(name, email, password string) error
	UpdatePassword(email, password string) error
	// get user from database if email and password are valid
	Authenticate(email, password string) (User, error)
	// store user in Fiber session
	LoginAsUser(c fiber.Ctx, user User) error
	// authenticate user and store in Fiber session
	LoginAs(c fiber.Ctx, email, password string) (User, error)
	emailAuthenticate(email string) (User, error)
	EmailLoginAs(c fiber.Ctx, email string) (User, error)
	Logout(c fiber.Ctx) error
	Exists(email string) (bool, error)
	AssignRole(email, role string) error
	RemoveRole(email, role string) error
	ParseFromCSV(path string) error
	GetAll(limit int) []User
	Get(userID int) User

	Delete(userID int) error
}

type MetaMap map[string]any

type User struct {
	Created        time.Time
	Meta           MetaMap
	Name           string
	Email          string
	Roles          string
	HashedPassword []byte
	ID             int
}

/*
const maxBufferSize = 64 * 1024 * 4

var bufPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

func getBuffer() *bytes.Buffer {
	buf := bufPool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}

func putBuffer(buf *bytes.Buffer) {
	if buf.Cap() > maxBufferSize {
		return
	}
	buf.Reset()
	bufPool.Put(buf)
}

func (m MetaMap) GobEncode() ([]byte, error) {
	start := time.Now()
	defer func() {
		fmt.Printf("meta encode time: %v\n", time.Since(start))
	}()

	buf := getBuffer()
	defer putBuffer(buf)

	if err := gob.NewEncoder(buf).Encode(map[string]any(m)); err != nil {
		return nil, err
	}
	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

func (m *MetaMap) GobDecode(data []byte) error {
	start := time.Now()
	defer func() {
		fmt.Printf("meta decode time: %v\n", time.Since(start))
	}()

	var raw map[string]any
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&raw); err != nil {
		return err
	}
	*m = MetaMap(raw)
	return nil
}
*/

type UserManager struct {
	db    *sql.DB
	store *session.Store
	// UserIdleTimeout time.Duration
}

func NewUserManager(newDB *sql.DB, newStore *session.Store) *UserManager {
	return &UserManager{
		db:    newDB,
		store: newStore,
	}
}

var _ UserManagerInterface = (*UserManager)(nil)

func (um *UserManager) Delete(userID int) error {
	query := `
	DELETE FROM users
	WHERE id = ?
	`
	result, err := um.db.Exec(query, userID)
	if err != nil {
		return fmt.Errorf("delete user exec error: %v", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user rows affected error: %v", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("delete user error: no users deleted")
	}
	return nil
}

func (um *UserManager) Get(userID int) User {
	var defaultUser User
	query := `
	SELECT name,email,roles,created
	FROM users
	WHERE id = ?
	`
	row := um.db.QueryRow(query, userID)
	if row == nil {
		log.Errorf("get user query row error: row not found")
		return defaultUser
	}
	var user User
	err := row.Scan(
		&user.Name,
		&user.Email,
		&user.Roles,
		&user.Created,
	)
	if err != nil {
		log.Errorf("get user scan error: %v", err)
	}
	user.ID = userID
	return user
}

func (u User) HasRole(role string) bool {
	return strings.Contains(u.Roles, "|"+role+"|")
}

func (m *UserManager) GetAll(limit int) []User {
	var users []User
	query := `
	SELECT id,name,email,roles,created FROM users
	LIMIT ?
	`
	rows, err := m.db.Query(query, limit)
	if err != nil {
		log.Errorf("get all users exec error: %v", err)
		return users
	}
	for rows.Next() {
		var user User
		err = rows.Scan(&user.ID, &user.Name, &user.Email, &user.Roles, &user.Created)
		if err != nil {
			log.Errorf("get all users scan error: %v", err)
		}
		users = append(users, user)
	}
	return users
}

func (m *UserManager) ParseFromCSV(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	csvReader := csv.NewReader(file)
	records, err := csvReader.ReadAll()
	if err != nil {
		return err
	}
	for _, record := range records {
		if len(record) >= 3 {
			m.Create(record[0], record[1], "")
			for role := range strings.SplitSeq(record[2], ";") {
				m.AssignRole(record[1], role)
			}
		}
	}
	return nil
}

func InitUsers(db *sql.DB, appName string) {
	helpers.RunMigration(strings.ReplaceAll(`
	USE <appName>;

CREATE TABLE IF NOT EXISTS users (
    id INTEGER NOT NULL PRIMARY KEY AUTO_INCREMENT,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL,
    roles VARCHAR(255) NOT NULL,
    hashed_password CHAR(60) NOT NULL,
    created DATETIME NOT NULL,
	UNIQUE KEY users_uc_email (email)
);

	`, "<appName>", appName), db)
}

func (m *UserManager) Create(name, potentialEmail, password string) error {
	em, err := mail.ParseAddress(potentialEmail)
	if err != nil {
		return fmt.Errorf("create user error: parse email: %v", err)
	}
	email := em.Address
	if exists, err := m.Exists(email); exists {
		return fmt.Errorf("create user error: user already exists: %v", err)
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	stmt := `
	INSERT INTO users (name, email, roles, hashed_password, created)
    VALUES(?, ?, ?, ?, UTC_TIMESTAMP())
	`
	_, err = m.db.Exec(stmt, html.EscapeString(name), email, "|user|", string(hashedPassword))
	if err != nil {
		if mySQLError, ok := errors.AsType[*mysql.MySQLError](err); ok {
			if mySQLError.Number == 1062 && strings.Contains(mySQLError.Message, "users_uc_email") {
				return ErrDuplicateEmail
			}
		}
		return err
	}
	return nil
}

func (m *UserManager) UpdatePassword(email, password string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("update password generate hash error: %v", err)
	}
	query := `
	UPDATE users
	SET hashed_password = ?
	WHERE email = ?
	`
	_, err = m.db.Exec(query, hashedPassword, email)
	if err != nil {
		return fmt.Errorf("update password exec error: %v", err)
	}
	return nil
}

func (m *UserManager) AssignRole(email, role string) error {
	selectStmt := `SELECT id, roles FROM users WHERE email = ?`

	var roles string
	var id int

	err := m.db.QueryRow(selectStmt, email).Scan(&id, &roles)

	if err != nil {
		return err
	}

	// log.Infof("%s has roles: %s", email, roles)

	newRoles := roles
	if !strings.Contains(roles, "|"+role+"|") {
		newRoles += "|" + role + "|"

		// log.Infof("setting new roles to: %s", newRoles)

		updateStmt := `UPDATE users
		SET roles = ?
		WHERE email = ?
		`
		result, err := m.db.Exec(updateStmt, newRoles, email)
		if err != nil {
			return err
		}
		_, err = result.RowsAffected()
		if err != nil {
			return err
		}
		log.Infof("updated roles to: %s", newRoles)
	}

	return nil
}

func (m *UserManager) RemoveRole(email, role string) error {
	selectStmt := `SELECT id, roles FROM users WHERE email = ?`

	var roles string
	var id int

	err := m.db.QueryRow(selectStmt, email).Scan(&id, &roles)

	if err != nil {
		return err
	}

	// log.Infof("%s has roles: %s", email, roles)

	newRoles := roles
	if strings.Contains(roles, "|"+role+"|") {
		newRoles = strings.ReplaceAll(newRoles, "|"+role+"|", "")

		// log.Infof("setting new roles to: %s", newRoles)

		updateStmt := `UPDATE users
		SET roles = ?
		WHERE email = ?
		`
		result, err := m.db.Exec(updateStmt, newRoles, email)
		if err != nil {
			return err
		}
		_, err = result.RowsAffected()
		if err != nil {
			return err
		}
		log.Infof("updated roles to: %s", newRoles)
	}

	return nil
}

func (m *UserManager) emailAuthenticate(email string) (User, error) {
	var user User
	stmt := "SELECT id, name, roles FROM users WHERE email = ?"
	err := m.db.QueryRow(stmt, email).Scan(&user.ID, &user.Name, &user.Roles)
	if err != nil {
		return User{}, err
	}
	user.Email = email
	return user, nil
}

func (m *UserManager) Authenticate(email, password string) (User, error) {
	var user User
	stmt := "SELECT id, name, roles, hashed_password FROM users WHERE email = ?"
	err := m.db.QueryRow(stmt, email).Scan(&user.ID, &user.Name, &user.Roles, &user.HashedPassword)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return user, ErrInvalidCredentials
		} else {
			return user, err
		}
	}
	err = bcrypt.CompareHashAndPassword(user.HashedPassword, []byte(password))
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return user, ErrInvalidCredentials
		} else {
			return user, err
		}
	}
	user.Email = email
	return user, nil
}

func (m *UserManager) EmailLoginAs(c fiber.Ctx, email string) (User, error) {
	user, err := m.emailAuthenticate(email)
	if err != nil {
		return User{}, fmt.Errorf("credentials error: %v", err)
	}
	if err != nil {
		return User{}, fmt.Errorf("credentials error: %v", err)
	}

	sess, err := m.store.Get(c)
	if err != nil {
		return User{}, fmt.Errorf("get session error: %v", err)
	}
	defer sess.Release()
	if err := sess.Reset(); err != nil {
		return User{}, fmt.Errorf("reset session error: %v", err)
	}

	user.HashedPassword = nil
	sess.Set("user", user)
	// sess.SetIdleTimeout(m.UserIdleTimeout)
	// sess.SetIdleTimeout(m.sessionIdleTimeout)

	if err := sess.Save(); err != nil {
		return User{}, fmt.Errorf("save session error: %v", err)
	}
	return user, nil
}

func (m *UserManager) LoginAs(c fiber.Ctx, email, password string) (User, error) {
	user, err := m.Authenticate(email, password)
	if err != nil {
		return User{}, fmt.Errorf("credentials error: %v", err)
	}

	sess, err := m.store.Get(c)
	if err != nil {
		return User{}, fmt.Errorf("get session error: %v", err)
	}
	defer sess.Release()
	if err := sess.Reset(); err != nil {
		return User{}, fmt.Errorf("reset session error: %v", err)
	}

	user.HashedPassword = nil
	sess.Set("user", user)
	// sess.SetIdleTimeout(m.UserIdleTimeout)
	// sess.SetIdleTimeout(m.sessionIdleTimeout)

	if err := sess.Save(); err != nil {
		return User{}, fmt.Errorf("save session error: %v", err)
	}

	return user, nil
}

func (m *UserManager) LoginAsUser(c fiber.Ctx, user User) error {
	sess, err := m.store.Get(c)
	if err != nil {
		return fmt.Errorf("get session error: %v", err)
	}
	defer sess.Release()
	if err := sess.Reset(); err != nil {
		return fmt.Errorf("reset session error: %v", err)
	}

	user.HashedPassword = nil
	sess.Set("user", user)
	// sess.SetIdleTimeout(m.UserIdleTimeout)
	// sess.SetIdleTimeout(m.sessionIdleTimeout)

	if err := sess.Save(); err != nil {
		return fmt.Errorf("save session error: %v", err)
	}

	return nil
}

func (m *UserManager) Logout(c fiber.Ctx) error {
	if h := csrf.HandlerFromContext(c); h != nil {
		h.DeleteToken(c)
	}
	sess, err := m.store.Get(c)
	if err != nil {
		return err
	}
	defer sess.Release()

	if err := sess.Reset(); err != nil {
		return err
	}
	c.Locals("user", nil)
	return nil
}

func (m *UserManager) Exists(email string) (bool, error) {
	var exists bool
	stmt := "SELECT EXISTS(SELECT true FROM users WHERE email = ?)"
	err := m.db.QueryRow(stmt, email).Scan(&exists)
	return exists, err
}

func RequireRole(role string, store *session.Store, flash *Flash) fiber.Handler {
	return func(c fiber.Ctx) error {
		/*
				sess, err := store.Get(c)
				defer sess.Release()
				if err != nil {
					return c.SendStatus(fiber.StatusInternalServerError)
				}

				user, ok := sess.Get("user").(User)

			// redirect if user value is not set in session
			if !ok {
				flash.Set(c, "next-page", c.OriginalURL())
				return c.Redirect().With("warning", "You need to be logged in").To("/login")
			}
		*/

		user := flash.getUser(c)
		if user.Name == "" || user.Email == "" {
			// flash.set(c, "next-page", c.OriginalURL())
			flash.SetCookie(c, "next-page", c.OriginalURL())
			return c.Redirect().With("warning", "You need to be logged in").To("/login")
		}

		// redirect if user roles are not defined in session
		if user.Roles == "" {
			// flash.set(c, "next-page", c.OriginalURL())
			flash.SetCookie(c, "next-page", c.OriginalURL())
			return c.Redirect().With("warning", "You need to be logged in").To("/login")
		}

		// redirect if user session does not specify the required role
		if !strings.Contains(user.Roles, "|"+role+"|") {
			var roleWarning strings.Builder
			roleWarning.WriteString("You need to be logged in as ")
			roleWarning.WriteString(role)
			// flash.set(c, "next-page", c.OriginalURL())
			flash.SetCookie(c, "next-page", c.OriginalURL())
			return c.Redirect().With("warning", roleWarning.String()).To("/login")
		}
		return c.Next()
	}
}
