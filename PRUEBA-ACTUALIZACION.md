# Prueba de actualización en Windows sin CLI

La prerelease privada de prueba es [v2.1.902](https://github.com/kaindanin/foundry-server-manager/releases/tag/v2.1.902). La descarga inicial es **Gestor-Prueba-Inicial.exe**. El gestor descarga **Gestor-Foundry.exe** al aplicar la actualización.

1. Descarga **Gestor-Prueba-Inicial.exe** en una carpeta nueva con permiso de escritura. Con los servidores detenidos, cierra el gestor habitual desde la bandeja. La aplicación admite una sola instancia.
2. Abre la copia de prueba, que indica 2.1. Pulsa **Buscar actualización**. Introduce en el navegador el código que muestra el gestor y autoriza **Foundry Updates - kaindanin** con tu cuenta con acceso al repositorio.
3. Cuando el gestor confirme la autorización, vuelve a pulsar **Buscar actualización**. Cancela la primera oferta y comprueba que la copia sigue indicando 2.1.
4. Con una instancia de prueba iniciada desde el gestor, comprueba que el botón pide detenerla. Detén también cualquier servidor iniciado por fuera del gestor.
5. Acepta la actualización. El gestor comprueba el tamaño y el SHA-256, sustituye la copia de prueba y se abre de nuevo indicando 2.1.902. El mismo botón debe comunicar que ya está al día.
6. Comprueba que las preferencias y la carpeta de servidores siguen disponibles. Para volver al gestor habitual, sal desde la bandeja y abre el ejecutable original.

Ambas copias portátiles usan el identificador público de la GitHub App privada. La App está instalada únicamente en este repositorio con permisos de lectura de contenidos y metadatos. El gestor guarda la credencial en el Administrador de credenciales del usuario de Windows y vuelve a pedir autorización si el acceso caduca o se revoca.

GitHub Actions prueba la descarga privada y la sustitución en Windows con su propia credencial de lectura, además de escribir y leer una credencial ficticia en Windows. El inicio de sesión de Álvaro y la autorización en el navegador se validan por separado al usar la copia inicial.
