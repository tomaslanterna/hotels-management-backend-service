# Deploy en AWS (EC2)

La API corre en la EC2 **`melollevas-api-test`** (sa-east-1, t4g.micro ARM64, Amazon Linux 2023), compartida con la API de me lo llevas. La base sigue en Neon y Render queda como respaldo.

| Qué | Dónde |
| :--- | :--- |
| URL pública | `https://sigema.18-228-200-158.sslip.io` (Caddy, certificado de Let's Encrypt) |
| Servicio | `sigema.service`, puerto 8081 (solo accesible por Caddy; el security group abre 80 y 443) |
| Binario | `/opt/sigema/api`, bajado de `s3://melollevas-test-314764577846-sa-east-1/deploy/sigema-api` |
| Variables | `/etc/sigema/sigema.env` (solo root) |
| Firebase | `/etc/secrets/sigema-app-firebase-adminsdk-fbsvc-26868e797a.json` (solo root) |
| Fotos | Bucket privado `sigema-fotos-314764577846-sa-east-1` (sa-east-1), carpeta `hotels/` |
| Script de deploy | `/usr/local/bin/sigema-deploy` |
| Acceso | Administrador de sesiones (SSM). No hay clave SSH ni puerto 22 abierto. |

Los archivos de esta carpeta son la copia de lo que está instalado: [`sigema.service`](sigema.service), [`sigema-deploy`](sigema-deploy) y [`Caddyfile.sigema`](Caddyfile.sigema).

> La instancia es del stack de CloudFormation `melollevas-test` (entorno de prueba de otro proyecto). **Si se borra ese stack, se cae SIGEMA.** El rol de la instancia tiene una política extra, `sigema-api`, que deja leer `/sigema/prod/*` de Parameter Store y leer y escribir fotos en `sigema-fotos-314764577846-sa-east-1/hotels/*` (`s3:PutObject` y `s3:GetObject`; nada de listar ni borrar).

## Publicar una versión nueva

1. **Migraciones primero.** Si la versión sube `postgres.RequiredSchemaVersion`, aplicá las migraciones antes del deploy: primero en una rama de Neon y después en producción, siempre con OK explícito (ver `AGENTS.md`). Si no, la API no arranca.
2. **Compilar** (desde la raíz del repo):
   ```bash
   deploy/aws/build.sh
   ```
3. **Subir** `sigema-api` al bucket `melollevas-test-314764577846-sa-east-1`, en la carpeta `deploy/`, con el nombre `sigema-api` (consola de S3 → **Cargar**, o `aws s3 cp sigema-api s3://melollevas-test-314764577846-sa-east-1/deploy/sigema-api`).
4. **Instalar**: consola de EC2 → `melollevas-api-test` → **Conectar** → **Administrador de sesiones** → **Conectar**, y:
   ```bash
   sudo sigema-deploy
   ```
   Termina con `sigema: ok`. Si falla, muestra las últimas líneas del log.

## Secretos

`sigema-deploy` los toma de **Parameter Store** si existe `/sigema/prod/DATABASE_URL` (SecureString, región sa-east-1): `DATABASE_URL`, `JWT_SECRET` y, opcionales, `FIREBASE_CREDENTIALS_JSON`, `FIREBASE_STORAGE_BUCKET` y `PHOTOS_S3_BUCKET`. Si no existe, usa `/etc/sigema/sigema.env` y el JSON de `/etc/secrets` tal como están.

Formato de `/etc/sigema/sigema.env` (valores entre comillas simples; nunca en git):

```text
APP_ENV=production
PORT=8081
JWT_TTL=12h
DATABASE_URL='...'
JWT_SECRET='...'
FIREBASE_STORAGE_BUCKET=''
PHOTOS_S3_BUCKET='sigema-fotos-314764577846-sa-east-1'
PHOTOS_S3_REGION=sa-east-1
```

## Fotos

Las fotos (órdenes, novedades, controles y Ken-Fix) se guardan en el bucket `sigema-fotos-314764577846-sa-east-1`: acceso público bloqueado, cifrado SSE-S3 y dueño del bucket como dueño de los objetos. La API sube cada foto con el rol de la instancia y la muestra con una URL prefirmada que vence en una hora. No hace falta CORS: el front las usa en `<img>` y enlaces.

Render (respaldo) no tiene credenciales de AWS: si se vuelve a Render, las fotos guardadas en S3 no se ven hasta volver a AWS.

Sin JSON de Firebase, agregá `FIREBASE_CREDENTIALS_FILE=` (los push quedan en el log). `JWT_SECRET` tiene que ser el mismo que en Render para que las sesiones sirvan en las dos.

## Front y vuelta atrás

- Vercel (Production) usa `NEXT_PUBLIC_API_URL=https://sigema.18-228-200-158.sslip.io`. Si no está definida, el front usa Render (`src/services/apiConfig.ts`).
- **Volver a Render:** en Vercel, borrar `NEXT_PUBLIC_API_URL` de Production (o ponerle `https://sigema-backend.onrender.com`) y hacer redeploy.
- La app Android lleva la URL adentro: para que use AWS hay que compilarla de nuevo con la variable definida.

## Diagnóstico

```bash
sudo systemctl status sigema
sudo journalctl -u sigema -n 50 --no-pager -o cat
curl -s http://127.0.0.1:8081/health
```

La instalación inicial (unidad, script, sitio en Caddy) se hizo por SSM. Para repetirla en otra instancia: copiar `sigema.service` a `/etc/systemd/system/`, `sigema-deploy` a `/usr/local/bin/` (`chmod 700`), agregar `Caddyfile.sigema` al Caddyfile y validarlo (`caddy validate`) antes de `caddy reload`, y correr `systemctl daemon-reload && systemctl enable sigema`.
