package models

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/gofiber/fiber/v3/middleware/csrf"
	"github.com/gofiber/fiber/v3/middleware/session"
	"github.com/joashgobin/boiler-v2/helpers"
)

type RedirectBuilder struct {
	context fiber.Ctx
	flash   *Flash
	message string
}

// Redirect back to the previous route
func (rb RedirectBuilder) Back() error {
	return rb.context.Redirect().WithInput().With("message", rb.message).Back(rb.context.Get("Referer"))
}

// Redirect to a particular URL
func (rb RedirectBuilder) To(route string, args ...any) error {
	rb.context.Set("X-Redirect-Anchor", "hi")
	if len(args) > 0 {
		finalRoute := fmt.Sprintf(route, args...)
		// log.Infof("redirecting to %s", finalRoute)
		return rb.context.Redirect().WithInput().With("message", rb.message).To(finalRoute)
	}
	// log.Infof("redirecting to %s", route)
	return rb.context.Redirect().WithInput().With("message", rb.message).To(route)
}

// Redirect to a named route
func (rb RedirectBuilder) Route(routeName string) error {
	return rb.context.Redirect().WithInput().With("message", rb.message).Route(routeName)
}

// Redirect to a checkpoint or its fallback
func (rb RedirectBuilder) Checkpoint(checkpointName string) error {
	checkpoint := rb.flash.getCheckpoint(rb.context, checkpointName)
	// fmt.Println("checkpoint:", checkpoint)
	return rb.context.Redirect().WithInput().With("message", rb.message).With("checkpoint", "Returning to: "+strings.ReplaceAll(checkpointName, "-", " ")).To(checkpoint)
}

type Flash struct {
	store               *session.Store
	checkpointFallbacks map[string]string
}

func NewFlash(newStore *session.Store) *Flash {
	return &Flash{store: newStore, checkpointFallbacks: make(map[string]string)}
}

// Get checkpoint stored in user session otherwise return fallback
func (flash *Flash) getCheckpoint(c fiber.Ctx, checkpointName string) string {
	/*
		finalReturn := "/"
		fallback, exists := flash.checkpointFallbacks[checkpointName]
			sess, err := flash.store.Get(c)
			defer sess.Release()
			if err != nil {
				if exists {
					return fallback
				}
				return finalReturn
			}
			value := sess.Get(checkpointName)
			if value == nil {
				if exists {
					return fallback
				}
				return finalReturn
			}
			castedValue, ok := value.(string)
			if !ok {
				if exists {
					return fallback
				}
				return finalReturn
			}
			return castedValue
	*/
	finalReturn := "/"
	fallback, exists := flash.checkpointFallbacks[checkpointName]
	value := flash.Get(c, checkpointName, fallback)
	if value == "" {
		if exists {
			return fallback
		}
		return finalReturn
	}
	return value
}

// Create checkpoint along with its fallback URL
func (flash *Flash) CreateCheckpoint(checkpointName string, fallbackURL string) {
	flash.checkpointFallbacks[checkpointName] = fallbackURL
}

// Prefetch indicates to the browser a set of url enpoints to prefetch upon visiting the current handler
func (flash *Flash) Prefetch(c fiber.Ctx, urls ...string) {
	var urlChunk strings.Builder
	for i := range urls {
		urlChunk.WriteString(`<link rel="prefetch" href="`)
		urlChunk.WriteString(urls[i])
		urlChunk.WriteString(`" as="document">`)
	}
	c.Locals("prefetch", urlChunk.String())
}

// KeepCached indicates to the browser how long the current handler response should be cached
func (flash *Flash) KeepCached(c fiber.Ctx, maxAge int) {
	c.Set("Cache-Control", fmt.Sprintf("private,max-age=%d", maxAge))
}

// RegisterType registers a new data type for use in session
func (flash *Flash) RegisterType(value any) {
	flash.store.RegisterType(value)
}

// Get returns the value for a key if exists in the current session otherwise the default value specified
func (flash *Flash) Get[T any](c fiber.Ctx, key string, defaultValue T) T {
	// start := time.Now()

	// check for value in locals
	if localsCast, ok := c.Locals(key).(T); ok {
		// fmt.Printf("get from locals: %v (%v)\n", key, time.Since(start))
		return localsCast
	}

	// check for value in user meta
	if user, ok := c.Locals("user").(User); ok {
		if val, exists := user.Meta[key]; exists {
			// fmt.Printf("get from user meta: %v (%v)\n", key, time.Since(start))
			if userMetaCast, ok := val.(T); ok {
				return userMetaCast
			}
		}
	}

	// access value through session store
	sess, err := flash.store.Get(c)
	defer sess.Release()
	if err != nil {
		return defaultValue
	}
	value := sess.Get(key)
	if value == nil {
		// fmt.Printf("get from default: %v (%v)\n", key, time.Since(start))
		return defaultValue
	}
	castedValue, ok := value.(T)
	if !ok {
		return defaultValue
	}
	// fmt.Printf("get from session: %v (%v)\n", key, time.Since(start))
	return castedValue
}

func castTo[T any](value any, exampleValue T) (T, bool) {
	castedValue, ok := value.(T)
	return castedValue, ok
}

// GetMany returns the values for specified keys, otherwise returns the defaults
func (flash *Flash) GetMany(c fiber.Ctx, defaults map[string]any) map[string]any {
	// start := time.Now()
	values := make(map[string]any, len(defaults))

	for key, def := range defaults {
		// check for value in user meta
		if user, ok := c.Locals("user").(User); ok {
			if val, exists := user.Meta[key]; exists {
				// fmt.Printf("get from user meta: %v (%v)\n", key, time.Since(start))
				if userMetaCast, ok := helpers.CastWithExample(val, def); ok {
					values[key] = userMetaCast
					continue
				}
			}
		}

		// access value through session store
		sess, err := flash.store.Get(c)
		defer sess.Release()
		if err != nil {
			values[key] = def
			continue
		}
		value := sess.Get(key)
		if value == nil {
			// fmt.Printf("get from default: %v (%v)\n", key, time.Since(start))
			values[key] = def
			continue
		}
		castedValue, ok := helpers.CastWithExample(value, def)
		if !ok {
			values[key] = def
			continue
		}
		// fmt.Printf("get from session: %v (%v)\n", key, time.Since(start))
		values[key] = castedValue
	}
	// fmt.Printf("get many (%v values): %v\n", len(defaults), time.Since(start))
	return values
}

// Set sets/updates value for key in user meta
func (flash *Flash) Set(c fiber.Ctx, key string, value any) {
	// start := time.Now()
	if key == "user" {
		flash.set(c, "user", value)
		return
	}
	user := flash.getUser(c)
	if len(user.Meta) == 0 {
		user.Meta = make(map[string]any, 1)
	}

	updated := false
	if userValue, exists := user.Meta[key]; exists {
		if !reflect.DeepEqual(userValue, value) {
			user.Meta[key] = value
			updated = true
		}
	} else {
		user.Meta[key] = value
		updated = true
	}
	if updated {
		flash.set(c, "user", user)
		// fmt.Printf("set: %v (%v)\n", key, time.Since(start))
	}
}

func (flash *Flash) set(c fiber.Ctx, key string, value any) error {
	/*
		start := time.Now()
		defer func() {
			fmt.Printf("set %v (%v bytes): %v\n", value, reflect.TypeOf(value).Size(), time.Since(start))
		}()
	*/
	sess, err := flash.store.Get(c)
	defer sess.Release()
	if err != nil {
		return err
	}
	sess.Set(key, value)
	if err := sess.Save(); err != nil {
		return err
	}
	return nil
}

func (flash *Flash) getUser(c fiber.Ctx) User {
	user := flash.Get[User](c, "user", User{})
	// wipe password hash
	// user.HashedPassword = nil
	return user
}

// SetMany sets/updates multiple values for keys associated with the current session
func (flash *Flash) SetMany(c fiber.Ctx, pairs map[string]any) error {
	/*
		fmt.Println(c.Locals("user"))
		fmt.Println(pairs)
	*/
	// start := time.Now()

	user := flash.getUser(c)
	if len(user.Meta) == 0 {
		user.Meta = make(map[string]any, len(pairs))
	}
	// fmt.Println("user meta:", user.Meta)

	updated := false
	for key, value := range pairs {
		if userValue, exists := user.Meta[key]; exists {
			if !reflect.DeepEqual(userValue, value) {
				user.Meta[key] = value
				updated = true
			}
		} else {
			user.Meta[key] = value
			updated = true
		}
	}
	if updated {
		flash.set(c, "user", user)
		// fmt.Printf("set many (%v values): %v\n", len(pairs), time.Since(start))
	}
	return nil
}

func (flash *Flash) SetCookie(c fiber.Ctx, name, value string) {
	c.Cookie(&fiber.Cookie{
		Name:  name,
		Value: value,
		Path:  "/",
		// Expires:  time.Now().Add(24 * time.Hour),
		HTTPOnly: true,
		Secure:   true,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
}

func (flash *Flash) GetCookie(c fiber.Ctx, name, defaultValue string) string {
	return c.Cookies(name, defaultValue)
}

func IncludeSessionLocals(store *session.Store) fiber.Handler {
	return func(c fiber.Ctx) error {
		path := c.Path()
		if strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/.well-known/") {
			return c.SendStatus(fiber.StatusNotFound)
		}
		// fmt.Println("path:", path)

		c.Set("Cache-Control", "private,max-age=0")

		sess, err := store.Get(c)
		defer sess.Release()
		if err != nil {
			return err
		}

		// add values to locals
		user := sess.Get("user")
		c.Locals("user", user)
		c.Locals("csrf", csrf.TokenFromContext(c))
		c.Locals("canonical", c.OriginalURL())

		c.Locals("_messages", c.Redirect().Messages())
		c.Locals("old", c.Redirect().OldInputs())
		/*
			if c.Get("X-Requested-With") != "swup" {
				c.Locals("noswup", true)
			}
		*/

		updatedSession := false

		if user == nil {
			// start := time.Now()
			if sess.Get("idleUpdated") == nil {
				// log.Info("updated idle timeout")
				sess.SetIdleTimeout(time.Second * 90)
				sess.Set("idleUpdated", true)
				updatedSession = true
			}
			// fmt.Println("update idle timeout:", time.Since(start))
		}

		// save session once if any changes were made
		if updatedSession {
			if err := sess.Save(); err != nil {
				log.Errorf("error updating session info: %v", err)
			}
		}

		return c.Next()
	}
}

/*
func IncludeSessionLocals(store *session.Store) fiber.Handler {
	return func(c fiber.Ctx) error {
		// Always populate lightweight request locals
		c.Locals("csrf", csrf.TokenFromContext(c))
		c.Locals("canonical", c.OriginalURL())
		c.Locals("_messages", c.Redirect().Messages())
		c.Locals("old", c.Redirect().OldInputs())

		// Skip Valkey lookup & gob decoding entirely if the client has no session cookie
		if c.Cookies(store.SessionName) == "" { // Replace store.SessionName with your cookie name (default: "session_id")
			return c.Next()
		}

		c.Set("Cache-Control", "private,max-age=0")

		sess, err := store.Get(c)
		if err != nil {
			return err
		}
		defer sess.Release()

		user := sess.Get("user")
		c.Locals("user", user)

		return c.Next()
	}
}
*/

// NewRedirectBuilder returns a redirect builder with dependencies configured
func NewRedirectBuilder(flash *Flash, c fiber.Ctx, message string, args ...any) RedirectBuilder {
	if len(args) > 0 {
		message = fmt.Sprintf(message, args...)
	}
	return RedirectBuilder{context: c, message: message, flash: flash}
}
