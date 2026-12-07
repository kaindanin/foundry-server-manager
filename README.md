# Gestor de servidores de Foundry

Aplicación portátil para Windows x64 que localiza lanzadores `.bat` en la carpeta de servidores y permite iniciar y detener instancias de Foundry VTT desde una ventana y un solo icono de bandeja. No incluye Foundry VTT ni datos de mundos.

## Uso

- Carpeta de búsqueda inicial: `C:\Foundry\servers`. Examina las subcarpetas de forma recursiva.
- Si el lanzador está en `Jugador\Campaña\App\inicio.bat`, la instancia se muestra como **Campaña**. Renombrarla cambia el nombre de esa carpeta, no el del lanzador. No se corrigen las referencias externas a la ruta anterior.
- El botón **Detener** pide confirmación y fuerza el cierre del árbol de procesos iniciado por el gestor. Puede perder cambios sin guardar.
- La X manda el gestor a la bandeja. El menú del icono permite salir cuando no quedan instancias en ejecución.

Consulta [LEEME.txt](LEEME.txt) para los detalles de la versión 2.1.

## Desarrollo

Requiere Go 1.21 o posterior. Usa solo la biblioteca estándar.

```powershell
go test -count=1 ./...
go build -trimpath -ldflags "-H windowsgui -s -w" -o Gestor-Foundry.exe .
```

Ejecuta estos comandos en Windows x64. La versión 2.1 se ha compilado para Windows; falta confirmar con el usuario el cierre y la ausencia de terminal adicional en su máquina. Si un BAT lanza otra ventana explícitamente, el gestor no impide que se abra.
