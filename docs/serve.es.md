# Interfaz web de Bearings (`bearings serve`)

*English: [serve.md](serve.md)*

`bearings serve` inicia un servidor web local en tu computadora y abre tu
cuaderno en el navegador. Es el mismo cuaderno que usan los comandos de
`bearings`, mostrado como páginas que puedes leer y cambiar. Nada sale de tu
equipo: el servidor escucha solo en `127.0.0.1` y la página no hace peticiones
a otros sitios.

```
bearings serve [--port N] [--read-only] [--no-open] [--notebook DIR] [--lang en|es]
```

## Inicio rápido

Solo necesitas Go (1.27 o posterior, ver `cli/go.mod`) y `git`. Si
`GOTOOLCHAIN=auto` (el valor por defecto), Go descarga por sí mismo la
versión exacta de herramientas que necesita.

### Windows (PowerShell)

```powershell
git clone https://github.com/IvanM0206/bearings.git
cd bearings
git checkout <rama-o-etiqueta>
cd cli
go build -trimpath -o bearings.exe .\cmd\bearings
.\bearings.exe init --template trading-bots-developer --name "Mi primer rol"
.\bearings.exe serve
```

### macOS y Linux

```sh
git clone https://github.com/IvanM0206/bearings.git
cd bearings
git checkout <rama-o-etiqueta>
cd cli
go build -trimpath -o bearings ./cmd/bearings
./bearings init --template trading-bots-developer --name "Mi primer rol"
./bearings serve
```

Sustituye `<rama-o-etiqueta>` por la versión que quieras usar. Después:

1. `init --template` crea el cuaderno en `~/bearings` (o donde apunten
   `--notebook` o `BEARINGS_NOTEBOOK`). Solo funciona en un directorio vacío o
   nuevo. Ejecuta `./bearings init --list-templates` para ver las plantillas
   integradas (`trading-bots-developer` en inglés y `trading-bots-developer-es`
   en español). Si omites `--template`, empiezas con un cuaderno en blanco.
2. `serve` muestra una dirección y la abre en tu navegador.

Mantén la terminal abierta mientras usas la interfaz. Pulsa **Ctrl+C** para
detenerla.

## Opciones

| Opción | Significado |
|---|---|
| `--port N` | Escucha en el puerto `N` (de 0 a 65535). Sin ella, el sistema elige un puerto libre, así que la dirección cambia en cada ejecución. Usa un puerto fijo solo si lo necesitas. |
| `--read-only` | Muestra el cuaderno pero rechaza todo cambio desde el navegador. La línea de comandos sigue funcionando. |
| `--no-open` | No abre el navegador; solo muestra la dirección. Úsala en equipos compartidos (ver más abajo). |
| `--notebook DIR` | La carpeta del cuaderno. Por defecto: `$BEARINGS_NOTEBOOK`, y si no está definida, `~/bearings`. |
| `--lang en\|es` | Idioma de los mensajes que imprime el comando. La interfaz sigue el idioma que elijas en la página. |

## Qué verás

Al arrancar, `serve` muestra en la terminal:

```
http://127.0.0.1:52417/auth?token=...
```

- La dirección se imprime en la salida estándar y el navegador la abre. El
  `token` es un secreto aleatorio, válido durante toda la ejecución (no es de un solo
  uso). El servidor redirige a `/#token=...`; la página lee el token, lo guarda
  en esta pestaña del navegador (`sessionStorage`) y lo quita de la barra de
  direcciones y del historial. No se usa ninguna cookie. Mantén la dirección en
  privado: quien la tenga puede usar el cuaderno hasta que detengas el
  servidor.
- Cada pestaña del navegador es su propia sesión. Si abres la interfaz en una
  pestaña nueva escribiendo `http://127.0.0.1:PUERTO/`, o tras cerrar la
  pestaña, esa pestaña no tiene token y verás el mensaje *«Esta sesión no ha iniciado sesión. Abre la
  dirección que `bearings serve` imprimió en tu terminal...»*. Abre de
  nuevo la dirección de la terminal actual (una pestaña duplicada o recargada
  conserva su token; una abierta a mano, no).
- Detener el servidor (Ctrl+C) termina la sesión. Volver a arrancarlo genera
  otro token y, salvo que uses `--port`, otro puerto; las direcciones
  anteriores dejan de funcionar.
- Con `--read-only`, la terminal lo indica y la interfaz desactiva todo cambio.
- Los cambios se escriben directamente en los archivos de tu cuaderno, con las
  mismas comprobaciones de seguridad que los comandos. Si otro programa (o la
  línea de comandos) cambió un archivo después de que la página lo leyera, el
  cambio se rechaza por conflicto y no se sobrescribe nada. Recarga la página
  e inténtalo de nuevo.

## Modelo de seguridad

En pocas palabras:

- **Solo este equipo.** El servidor escucha en `127.0.0.1`, la dirección de
  bucle local. Otros equipos de tu red no pueden llegar a él. La dirección no
  es configurable.
- **Un secreto por ejecución.** El token tiene 256 bits aleatorios, se crea al
  arrancar el servidor y nunca se guarda. Toda petición a la API necesita la
  cabecera `Authorization: Bearer <token>`. Otros programas y otros usuarios de
  tu equipo no pueden leer el cuaderno por la API sin ella.
- **Sin cookie.** Los navegadores envían las cookies a todos los puertos de
  `127.0.0.1`, así que una cookie entregaría el token a cualquier otro servicio
  web local que visites. La página guarda el token en `sessionStorage`, que
  pertenece a esa dirección y puerto exactos, y solo lo envía a su propio
  servidor. El token viaja en el fragmento de la URL (`#token=...`), que los
  navegadores nunca envían a un servidor ni en `Referer`, y la página lo quita
  enseguida. El servidor no establece cookies e ignora las que reciba.
- **Nombres de host no válidos se rechazan.** Una página de otro sitio puede
  apuntar un nombre de dominio a `127.0.0.1` (DNS rebinding). El servidor solo
  responde a `127.0.0.1:PUERTO` y `localhost:PUERTO`; cualquier otro recibe
  `421`.
- **Otros sitios no pueden actuar por ti.** Los cambios exigen una cabecera
  `Origin` que coincida con el servidor y un cuerpo JSON. Las peticiones que el
  navegador marca como venidas de otro sitio se rechazan. El servidor nunca
  envía cabeceras CORS, así que otras páginas tampoco pueden leer respuestas.
- **Reglas estrictas de la página.** Cada respuesta lleva una
  Content-Security-Policy que permite scripts y estilos solo del propio
  servidor (sin código en línea, nada de otros hosts, sin `eval`), además de
  `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer` y una
  `Permissions-Policy` restrictiva. Las respuestas de la API nunca se guardan en
  caché.
- **Ninguna petición a terceros.** La interfaz va incrustada en el programa. No
  carga fuentes, scripts, analítica ni imágenes de otros sitios.
- **El texto del cuaderno es dato.** Los títulos y las notas se muestran como
  texto, nunca como HTML.
- **Modo de solo lectura.** `--read-only` rechaza todo cambio con `403`, sea
  cual sea lo que envíe la página.
- **Un token en la lista de procesos.** Mientras se lanza el navegador, la
  dirección (con el token) es un argumento del programa que la abre (`xdg-open`,
  `open` o `rundll32`). Otros usuarios del mismo equipo pueden verla en la lista
  de procesos durante ese momento (y, si el navegador no estaba ya abierto,
  mientras viva ese proceso del navegador). En un equipo compartido, usa `--no-open` y
  pega tú la dirección en el navegador. El token sigue valiendo hasta que
  detengas el servidor, así que no lo pegues en ningún otro lugar.

## Solución de problemas

**El navegador no se abre.** La terminal muestra *«No se pudo abrir el
navegador; abre tú mismo la dirección de arriba.»* Copia la dirección de la
terminal en tu navegador. En Linux hace falta tener instalado `xdg-open`. En un
equipo sin pantalla, usa `--no-open`.

**«no se puede escuchar en 127.0.0.1» (puerto en uso).** Otro programa usa el
puerto que pediste. Quita `--port` para obtener un puerto libre, o elige otro
número.

**401, o «Esta sesión no ha iniciado sesión».** Esta pestaña no tiene token (por ejemplo, escribiste la
dirección a mano o abriste una pestaña nueva) o pertenece a una ejecución
anterior. Abre la dirección que imprimió el `bearings serve` actual
(la que tiene `/auth?token=`). Si reiniciaste el servidor, usa la dirección
nueva.

**La página está en blanco.** Recarga la página. Comprueba que la terminal siga
mostrando el servidor en marcha y que la dirección sea
`http://127.0.0.1:PUERTO/...` con el puerto de esta ejecución. Si aun así no
carga, abre la consola de desarrollo del navegador, anota el primer error que
muestre e informa del problema indicando tu versión de Bearings.

**«Modo de solo lectura» y cambios rechazados.** Arrancaste con `--read-only`.
Detén el servidor y arráncalo sin esa opción.

**Un cambio dice que hay conflicto.** El archivo del cuaderno cambió después de
que la página lo leyera. Recarga la página, revisa qué cambió (por ejemplo con
`git diff` si usas `bearings sync`) y vuelve a hacer el cambio.

## Para colaboradores

La documentación técnica (rutas de la API, formato de errores y cómo se genera
la interfaz) está solo en inglés, en la sección *For contributors* de
[serve.md](serve.md#for-contributors).

## Relacionados

- [`cli/README.es.md`](../cli/README.es.md): la herramienta de línea de comandos `bearings`.
- [`mcp.es.md`](mcp.es.md): el servidor MCP (`bearings mcp`) para asistentes de IA.
