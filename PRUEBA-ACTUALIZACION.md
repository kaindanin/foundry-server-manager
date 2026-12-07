# Prueba de actualización en Windows

La prueba usa la prerelease privada `v2.1.901`. GitHub Actions compila dos ejecutables de la rama. Antes de probar, comprueba que la ejecución de «Prueba de actualización portátil» terminó correctamente y que la prerelease incluye ambos archivos.

El gestor usa GitHub CLI desde `%ProgramFiles%\GitHub CLI\gh.exe`. La cuenta autenticada en github.com debe poder leer las releases y sus archivos en este repositorio. Comprueba el acceso con `gh api repos/kaindanin/foundry-server-manager/releases/tags/v2.1.901 --jq .tag_name`. Configura el acceso únicamente en el equipo autorizado. Nunca guardes un token en el repositorio o junto al ejecutable.

1. Con el permiso del dueño del equipo, descarga **Gestor-Prueba-Inicial.exe** en una carpeta nueva con permiso de escritura. Cierra el gestor habitual desde la bandeja con sus servidores detenidos. La aplicación admite una sola instancia.
2. Abre la copia inicial. Pulsa **Buscar actualización**. Cancela la oferta y comprueba que sigue indicando 2.1.
3. Con una instancia de prueba iniciada, verifica que el botón pide detener los servidores. Detén la instancia y cualquier servidor abierto por fuera.
4. Acepta la oferta. El gestor verifica el tamaño y SHA-256 del ejecutable y sustituye la copia de prueba. Debe volver a abrirse indicando 2.1.901. El mismo botón debe comunicar que ya está al día.
5. Confirma que siguen disponibles la carpeta de servidores y las preferencias. Para volver al gestor habitual, sal de la copia de prueba y abre el ejecutable original.

Las compilaciones normales consultan la última release estable. Solo los dos ejecutables de prueba consultan la etiqueta de prerelease fijada al compilarlos. El activo de actualización debe llamarse Gestor-Foundry.exe e incluir el digest SHA-256 de GitHub.
