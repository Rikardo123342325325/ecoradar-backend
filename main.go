package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

// ==========================================
// 1. ESTRUCTURAS ORIGINALES Y DE SEGUIMIENTO
// ==========================================

type Reporte struct {
	ID                 int     `json:"id_reportes"`
	Titulo             string  `json:"titulo"`
	Descripcion        string  `json:"descripcion"`
	Latitud            float64 `json:"latitud"`
	Longitud           float64 `json:"longitud"`
	Estado             string  `json:"estado"`
	Fotografia         string  `json:"fotografia"`
	Categoria          string  `json:"categoria"`
	Fecha              string  `json:"fecha"`
	BrigadaAsignada    string  `json:"brigada_asignada"`
	ComentarioBrigada  string  `json:"comentario_brigada"`
	FotoEvidencia      string  `json:"foto_evidencia"`
	FechaActualizacion string  `json:"fecha_actualizacion"`
}

type NuevoReporte struct {
	IdUsuario    int     `form:"id_usuario"`
	IdCategorias int     `form:"id_categorias"`
	Titulo       string  `form:"titulo"`
	Descripcion  string  `form:"descripcion"`
	Latitud      float64 `form:"latitud"`
	Longitud     float64 `form:"longitud"`
}

type LoginData struct {
	Correo     string `json:"correo"`
	Contrasena string `json:"contrasena"`
}

type EstadoUpdate struct {
	NuevoEstado string `json:"nuevo_estado"`
}

// ==========================================
// 2. ESTRUCTURAS DE DASHBOARD Y BRIGADAS
// ==========================================

type Brigada struct {
	ID             int    `json:"id"`
	Nombre         string `json:"nombre"`
	Dependencia    string `json:"dependencia"`
	Especialidad   string `json:"especialidad"`
	Responsable    string `json:"responsable"`
	Telefono       string `json:"telefono"`
	Correo         string `json:"correo"`
	Ubicacion      string `json:"ubicacion"`
	Tareas         string `json:"tareas"`
	Estado         string `json:"estado"`
	Color          string `json:"color"`
	FotoBrigadista string `json:"foto_brigadista"`
	Activo         int    `json:"activo"`
	FechaBaja      string `json:"fecha_baja"`
	MotivoBaja     string `json:"motivo_baja"`
}

type BrigadaLoginInput struct {
	Correo   string `json:"correo"`
	Password string `json:"password"`
}

type BajaBrigadaInput struct {
	Motivo string `json:"motivo"`
}

type Alerta struct {
	ID          int    `json:"id"`
	Titulo      string `json:"titulo"`
	Descripcion string `json:"descripcion"`
	Tipo        string `json:"tipo"`
}

type Zona struct {
	ID           int    `json:"id"`
	Nombre       string `json:"nombre"`
	Descripcion  string `json:"descripcion"`
	EstadoActual string `json:"estado_actual"`
	Color        string `json:"color"`
}

type UsuarioAdmin struct {
	ID     int    `json:"id"`
	Nombre string `json:"nombre"`
	Correo string `json:"correo"`
	Rol    string `json:"rol"`
	Estado string `json:"estado"`
}

// Utilidad para encriptar contraseñas sin paquetes externos
func hashPassword(pass string) string {
	sum := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(sum[:])
}

// Utilidad para subir archivos a Cloudinary
func subirACloudinary(fileHeader *multipart.FileHeader, carpeta string) (string, error) {
	openedFile, err := fileHeader.Open()
	if err != nil {
		return "", err
	}
	defer openedFile.Close()

	cld, err := cloudinary.NewFromParams(
		os.Getenv("CLOUDINARY_CLOUD_NAME"),
		os.Getenv("CLOUDINARY_API_KEY"),
		os.Getenv("CLOUDINARY_API_SECRET"),
	)
	if err != nil {
		return "", err
	}

	resp, err := cld.Upload.Upload(context.Background(), openedFile, uploader.UploadParams{
		Folder: carpeta,
	})
	if err != nil {
		return "", err
	}

	if resp.SecureURL != "" {
		return resp.SecureURL, nil
	}
	return resp.URL, nil
}

// ==========================================
// 3. MOTOR DEL SERVIDOR (MAIN)
// ==========================================

func main() {
	dsn := "avnadmin:AVNS_z1CZB540pqCrdxWXGYB@tcp(ecoradar-bd-ricardoruiz-3eaf.k.aivencloud.com:27416)/defaultdb?parseTime=true&tls=skip-verify"
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal("Error conectando a la BD:", err)
	}

	db.SetConnMaxLifetime(time.Minute * 1)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	db.SetConnMaxIdleTime(time.Minute * 1)

	os.MkdirAll("uploads", os.ModePerm)

	r := gin.Default()

	// CORS
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	r.Static("/uploads", "./uploads")

	// RUTA GET: Verificar estado
	r.GET("/api/status", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"mensaje": "API en línea y BD conectada establemente"})
	})

	// RUTA DELETE: Eliminar reporte permanentemente
	r.DELETE("/api/reportes/:id", func(c *gin.Context) {
		id := c.Param("id")
		_, err := db.Exec("DELETE FROM tbreportes WHERE id_reportes = ?", id)
		if err != nil {
			log.Println("Error al eliminar reporte:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"mensaje": "Reporte eliminado permanentemente"})
	})

	// RUTA GET: Obtener todos los reportes con su Categoría y seguimiento de brigada
	r.GET("/api/reportes", func(c *gin.Context) {
		query := `
			SELECT r.id_reportes, r.titulo, r.descripcion, r.latitud, r.longitud, 
				   IFNULL(r.estado, 'Pendiente'), IFNULL(r.fotografia, ''), IFNULL(cat.nombre_categorias, 'General'),
				   IFNULL(r.fecha_creacion, NOW()),
				   IFNULL(r.brigada_asignada, ''), IFNULL(r.comentario_brigada, ''),
				   IFNULL(r.foto_evidencia, ''), IFNULL(CAST(r.fecha_actualizacion AS CHAR), '')
			FROM tbreportes r
			LEFT JOIN tbcategorias cat ON r.id_categorias = cat.id_categorias
		`
		rows, err := db.Query(query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		var reportes []Reporte
		for rows.Next() {
			var rep Reporte
			if err := rows.Scan(
				&rep.ID, &rep.Titulo, &rep.Descripcion, &rep.Latitud, &rep.Longitud,
				&rep.Estado, &rep.Fotografia, &rep.Categoria, &rep.Fecha,
				&rep.BrigadaAsignada, &rep.ComentarioBrigada, &rep.FotoEvidencia, &rep.FechaActualizacion,
			); err != nil {
				log.Println("Error leyendo fila:", err)
				continue
			}
			reportes = append(reportes, rep)
		}
		c.JSON(http.StatusOK, reportes)
	})

	// RUTA POST: Crear un nuevo reporte (Ciudadano)
	r.POST("/api/reportes", func(c *gin.Context) {
		idUsuario, _ := strconv.Atoi(c.PostForm("id_usuario"))
		idCategorias, _ := strconv.Atoi(c.PostForm("id_categorias"))
		titulo := c.PostForm("titulo")
		descripcion := c.PostForm("descripcion")
		latitud, _ := strconv.ParseFloat(c.PostForm("latitud"), 64)
		longitud, _ := strconv.ParseFloat(c.PostForm("longitud"), 64)

		urlFoto := ""
		formFile, errFoto := c.FormFile("fotografia")
		if errFoto == nil {
			uploadedURL, errUp := subirACloudinary(formFile, "ecoradar")
			if errUp != nil {
				log.Println("Error al subir a Cloudinary:", errUp)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Falló la subida de imagen a la nube"})
				return
			}
			urlFoto = uploadedURL
		}

		query := `
			INSERT INTO tbreportes (id_usuario, id_categorias, titulo, descripcion, latitud, longitud, fotografia, estado, fecha_creacion)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'Pendiente', NOW())
		`
		_, err := db.Exec(query, idUsuario, idCategorias, titulo, descripcion, latitud, longitud, urlFoto)
		if err != nil {
			log.Println("Error al guardar en MySQL:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo guardar el reporte en la base de datos"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"mensaje": "Reporte creado exitosamente", "foto_url": urlFoto})
	})

	// RUTA PUT: Actualizar estado desde el Admin
	r.PUT("/api/reportes/:id/estado", func(c *gin.Context) {
		id := c.Param("id")
		var datos EstadoUpdate
		if err := c.ShouldBindJSON(&datos); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}
		query := "UPDATE tbreportes SET estado = ?, fecha_actualizacion = NOW() WHERE id_reportes = ?"
		_, err := db.Exec(query, datos.NuevoEstado, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"mensaje": "Estado actualizado correctamente"})
	})

	// RUTA POST: Seguimiento y evidencia fotográfica del brigadista en campo
	r.POST("/api/reportes/:id/seguimiento", func(c *gin.Context) {
		id := c.Param("id")
		nuevoEstado := c.PostForm("nuevo_estado")
		brigadaNombre := c.PostForm("brigada_nombre")

		comentarioBrigada := c.PostForm("comentario")
		if comentarioBrigada == "" {
			comentarioBrigada = c.PostForm("comentario_brigada")
		}

		if nuevoEstado == "" {
			nuevoEstado = "En Proceso"
		}
		estadoCompuesto := nuevoEstado
		if brigadaNombre != "" {
			estadoCompuesto = nuevoEstado + " - " + brigadaNombre
		}

		urlEvidencia := ""
		formFile, errFoto := c.FormFile("foto_evidencia")
		if errFoto != nil {
			formFile, errFoto = c.FormFile("evidencia")
		}

		if errFoto == nil && formFile != nil {
			uploadedURL, errUp := subirACloudinary(formFile, "ecoradar_evidencias")
			if errUp != nil {
				log.Println("Error al subir evidencia a Cloudinary:", errUp)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo subir la foto de evidencia"})
				return
			}
			urlEvidencia = uploadedURL
		}

		var err error
		if urlEvidencia != "" {
			query := `
				UPDATE tbreportes 
				SET estado = ?, brigada_asignada = ?, comentario_brigada = ?, foto_evidencia = ?, fecha_actualizacion = NOW()
				WHERE id_reportes = ?
			`
			_, err = db.Exec(query, estadoCompuesto, brigadaNombre, comentarioBrigada, urlEvidencia, id)
		} else {
			query := `
				UPDATE tbreportes 
				SET estado = ?, brigada_asignada = ?, comentario_brigada = ?, fecha_actualizacion = NOW()
				WHERE id_reportes = ?
			`
			_, err = db.Exec(query, estadoCompuesto, brigadaNombre, comentarioBrigada, id)
		}

		if err != nil {
			log.Println("Error actualizando seguimiento:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al guardar seguimiento en MySQL"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"mensaje":        "Seguimiento y evidencia guardados correctamente",
			"foto_evidencia": urlEvidencia,
		})
	})

	// RUTA POST: Validar Login de Administrador
	r.POST("/api/login", func(c *gin.Context) {
		var login LoginData
		if err := c.ShouldBindJSON(&login); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		var id int
		var nombre string
		query := "SELECT id_usuarios, usuarios_nombre FROM tbusuarios WHERE usuarios_correo = ? AND usuarios_contrasena = ?"

		err := db.QueryRow(query, login.Correo, login.Contrasena).Scan(&id, &nombre)
		if err != nil {
			if err == sql.ErrNoRows {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Correo o contraseña incorrectos"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error interno del servidor: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"mensaje":    "Login exitoso",
			"token":      "eco_token_valido_xyz123",
			"usuario":    nombre,
			"id_usuario": id,
		})
	})

	// ==========================================
	// 4. RUTAS DE BRIGADAS (ALTA, LOGIN, BAJA)
	// ==========================================

	// Listar brigadas activas (o todas si ?incluir_bajas=true)
	r.GET("/api/brigadas", func(c *gin.Context) {
		incluirBajas := c.Query("incluir_bajas") == "true"
		query := `
			SELECT id, IFNULL(nombre,''), IFNULL(dependencia,'General'), IFNULL(especialidad,''),
				   IFNULL(responsable,''), IFNULL(telefono,''), IFNULL(correo,''),
				   IFNULL(ubicacion,'Base Central'), IFNULL(tareas,'0 reportes'), IFNULL(estado,'Disponible'),
				   IFNULL(color,'#2d6a4f'), IFNULL(foto_brigadista,''), IFNULL(activo, 1),
				   IFNULL(CAST(fecha_baja AS CHAR),''), IFNULL(motivo_baja,'')
			FROM brigadas
		`
		if !incluirBajas {
			query += " WHERE activo = 1"
		}
		query += " ORDER BY activo DESC, id DESC"

		rows, err := db.Query(query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		var lista []Brigada
		for rows.Next() {
			var b Brigada
			if err := rows.Scan(
				&b.ID, &b.Nombre, &b.Dependencia, &b.Especialidad,
				&b.Responsable, &b.Telefono, &b.Correo,
				&b.Ubicacion, &b.Tareas, &b.Estado,
				&b.Color, &b.FotoBrigadista, &b.Activo,
				&b.FechaBaja, &b.MotivoBaja,
			); err == nil {
				lista = append(lista, b)
			}
		}
		c.JSON(http.StatusOK, lista)
	})

	// Dar de alta una brigada con foto opcional
	r.POST("/api/brigadas/registro", func(c *gin.Context) {
		nombre := c.PostForm("nombre")
		dependencia := c.PostForm("dependencia")
		especialidad := c.PostForm("especialidad")
		responsable := c.PostForm("responsable")
		telefono := c.PostForm("telefono")
		ubicacion := c.PostForm("ubicacion")
		correo := c.PostForm("correo")
		password := c.PostForm("password")

		if nombre == "" || correo == "" || password == "" {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "Nombre, correo y contraseña obligatorios."})
			return
		}

		var existe int
		errCheck := db.QueryRow("SELECT COUNT(*) FROM brigadas WHERE correo = ?", correo).Scan(&existe)
		if errCheck == nil && existe > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "Ese correo ya está registrado."})
			return
		}

		urlFotoBrigadista := ""
		formFile, errFoto := c.FormFile("foto_brigadista")
		if errFoto == nil {
			uploadedURL, errUp := subirACloudinary(formFile, "ecoradar_brigadas")
			if errUp != nil {
				log.Println("Error subiendo foto de brigadista:", errUp)
				c.JSON(http.StatusInternalServerError, gin.H{"detail": "No se pudo subir la foto del brigadista."})
				return
			}
			urlFotoBrigadista = uploadedURL
		}

		passHash := hashPassword(password)
		query := `
			INSERT INTO brigadas (nombre, dependencia, especialidad, responsable, telefono, correo, password_hash, ubicacion, foto_brigadista, activo, estado)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 'Disponible')
		`
		res, err := db.Exec(query, nombre, dependencia, especialidad, responsable, telefono, correo, passHash, ubicacion, urlFotoBrigadista)
		if err != nil {
			log.Println("Error registrando brigada:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "Error al guardar la brigada en MySQL."})
			return
		}

		idInsertado, _ := res.LastInsertId()
		c.JSON(http.StatusOK, gin.H{
			"mensaje":         "Brigada registrada correctamente",
			"id":              idInsertado,
			"foto_brigadista": urlFotoBrigadista,
		})
	})

	// Iniciar sesión de brigada
	r.POST("/api/brigadas/login", func(c *gin.Context) {
		var creds BrigadaLoginInput
		if err := c.ShouldBindJSON(&creds); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "Datos inválidos."})
			return
		}

		var b Brigada
		var passHashDB string
		query := `
			SELECT id, IFNULL(nombre,''), IFNULL(dependencia,''), IFNULL(especialidad,''),
				   IFNULL(responsable,''), IFNULL(telefono,''), IFNULL(correo,''),
				   password_hash, IFNULL(ubicacion,''), IFNULL(estado,'Disponible'),
				   IFNULL(foto_brigadista,''), IFNULL(activo, 1), IFNULL(motivo_baja,'')
			FROM brigadas WHERE correo = ?
		`
		err := db.QueryRow(query, creds.Correo).Scan(
			&b.ID, &b.Nombre, &b.Dependencia, &b.Especialidad,
			&b.Responsable, &b.Telefono, &b.Correo,
			&passHashDB, &b.Ubicacion, &b.Estado,
			&b.FotoBrigadista, &b.Activo, &b.MotivoBaja,
		)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"detail": "Correo o contraseña incorrectos."})
			return
		}

		if passHashDB != hashPassword(creds.Password) {
			c.JSON(http.StatusUnauthorized, gin.H{"detail": "Correo o contraseña incorrectos."})
			return
		}

		if b.Activo == 0 {
			motivo := b.MotivoBaja
			if motivo == "" {
				motivo = "Sin motivo especificado"
			}
			c.JSON(http.StatusForbidden, gin.H{"detail": "Esta brigada fue dada de baja (" + motivo + ")."})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"mensaje": "Acceso correcto",
			"brigada": b,
		})
	})

	// Dar de baja una brigada (Baja lógica)
	r.PUT("/api/brigadas/:id/baja", func(c *gin.Context) {
		id := c.Param("id")
		var datos BajaBrigadaInput
		if err := c.ShouldBindJSON(&datos); err != nil || datos.Motivo == "" {
			datos.Motivo = "Baja operativa"
		}

		query := `
			UPDATE brigadas 
			SET activo = 0, estado = 'Dado de Baja', fecha_baja = NOW(), motivo_baja = ?
			WHERE id = ?
		`
		res, err := db.Exec(query, datos.Motivo, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "No se pudo dar de baja la brigada."})
			return
		}
		filas, _ := res.RowsAffected()
		if filas == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Brigada no encontrada."})
			return
		}

		c.JSON(http.StatusOK, gin.H{"mensaje": "Brigada dada de baja correctamente"})
	})

	// ==========================================
	// 5. RUTAS SECUNDARIAS ADMINISTRADOR
	// ==========================================

	r.GET("/api/alertas", func(c *gin.Context) {
		rows, err := db.Query("SELECT id_alerta, titulo, descripcion, tipo FROM tbalertas ORDER BY fecha_generacion DESC")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()
		var lista []Alerta
		for rows.Next() {
			var a Alerta
			if err := rows.Scan(&a.ID, &a.Titulo, &a.Descripcion, &a.Tipo); err == nil {
				lista = append(lista, a)
			}
		}
		c.JSON(http.StatusOK, lista)
	})

	r.GET("/api/zonas", func(c *gin.Context) {
		rows, err := db.Query("SELECT id_zona, nombre, descripcion, estado_actual, color_alerta FROM tbzonas")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()
		var lista []Zona
		for rows.Next() {
			var z Zona
			if err := rows.Scan(&z.ID, &z.Nombre, &z.Descripcion, &z.EstadoActual, &z.Color); err == nil {
				lista = append(lista, z)
			}
		}
		c.JSON(http.StatusOK, lista)
	})

	r.GET("/api/usuarios", func(c *gin.Context) {
		rows, err := db.Query("SELECT id_usuario, nombre, correo, rol, estado FROM tbusuarios_admin")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()
		var lista []UsuarioAdmin
		for rows.Next() {
			var u UsuarioAdmin
			if err := rows.Scan(&u.ID, &u.Nombre, &u.Correo, &u.Rol, &u.Estado); err == nil {
				lista = append(lista, u)
			}
		}
		c.JSON(http.StatusOK, lista)
	})

	r.POST("/api/ia/analisis", func(c *gin.Context) {
		var data []Reporte
		if err := c.ShouldBindJSON(&data); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		contexto := "Analiza estos reportes ciudadanos de Villahermosa y dime: 1. Patrón detectado. 2. Zona más crítica. 3. Una recomendación estratégica:\n"
		for _, r := range data {
			contexto += "- " + r.Categoria + ": " + r.Descripcion + " en " + r.Titulo + "\n"
		}

		apiKey := os.Getenv("GEMINI_API_KEY")
		urlIA := "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent?key=" + apiKey

		payload := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"parts": []map[string]string{
						{"text": contexto},
					},
				},
			},
		}

		jsonPayload, _ := json.Marshal(payload)
		resp, err := http.Post(urlIA, "application/json", bytes.NewBuffer(jsonPayload))

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al conectar con la IA"})
			return
		}
		defer resp.Body.Close()

		var result map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&result)
		c.JSON(http.StatusOK, result)
	})

	log.Println("Servidor corriendo en https://ecoradar-api.onrender.com")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	r.Run(":" + port)
}
