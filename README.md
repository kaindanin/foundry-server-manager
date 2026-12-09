# Gestor de servidores de Foundry

Aplicación portátil para Windows x64 que localiza lanzadores `.bat` en la carpeta de servidores y permite iniciar y detener instancias de Foundry VTT desde una ventana y un solo icono de bandeja. No incluye Foundry VTT ni datos de mundos.

## Uso

- Carpeta de búsqueda inicial: `C:\Foundry\servers`. Examina las subcarpetas de forma recursiva.
- Si el lanzador está en `Jugador\Campaña\App\inicio.bat`, la instancia se muestra como **Campaña**. Renombrarla cambia el nombre de esa carpeta, no el del lanzador. No se corrigen las referencias externas a la ruta anterior.
- El botón **Detener** pide confirmación y fuerza el cierre del árbol de procesos iniciado por el gestor. Puede perder cambios sin guardar.
- La X manda el gestor a la bandeja. El menú del icono permite salir cuando no quedan instancias en ejecución.

## Descargar y actualizar

Descarga **Gestor-Foundry.exe** de la [última versión estable](https://github.com/kaindanin/foundry-server-manager/releases/latest). Cierra la versión anterior desde la bandeja, con los servidores detenidos, antes de sustituir el ejecutable. El programa conserva el perfil y no instala nada.

Si vienes de la prueba 2.1.902 o del ZIP de prueba del arranque automático, haz esta descarga manual una vez: esas copias buscan una versión de prueba fija. Desde la 2.2.0, **Buscar actualización** consulta las versiones públicas estables, sin código, inicio de sesión ni GitHub CLI. El gestor solo ofrece versiones posteriores y comprueba el tamaño y el SHA-256 antes de reemplazar el ejecutable.

Consulta [LEEME.txt](LEEME.txt) para más detalles.

## Desarrollo

Requiere Go 1.21 o posterior. Usa solo la biblioteca estándar.

```powershell
go test -count=1 ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o Gestor-Foundry.exe .
```

Ejecuta estos comandos en Windows x64. Si un BAT lanza otra ventana explícitamente, el gestor no impide que se abra.

## Arranque automático por servidor

Selecciona una instancia y activa **Arranque automático**. El gestor guarda la
marca en su perfil de Windows. Al abrir el gestor, tras el primer escaneo, solo
inicia las instancias marcadas. Cambiar la marca no inicia ni detiene la instancia
en ese momento, ni hace que el gestor se inicie con Windows.

Si el proceso no puede lanzarse o termina durante los primeros 10 segundos, el
gestor reintenta a los 2 y 5 segundos (3 intentos en total). Si sigue fallando,
muestra qué instancia falló y su último error. Las demás pueden arrancar con
normalidad. Detener o desmarcar una instancia cancela sus reintentos. El gestor
no reinicia una instancia que se cae después de superar la ventana de arranque.

La comprobación se basa en los procesos de la instancia, no en la disponibilidad
de su web. No actives la opción para servidores que ya arranquen por fuera del
gestor, por ejemplo por el Programador de tareas de Windows.
