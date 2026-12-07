# Prueba de actualización en Windows

La prueba automatizada usa la prerelease privada `v2.1.901`. Para probar el botón con la autorización en el navegador, compila dos ejecutables nuevos una vez registrado el identificador público. Publica el destino como una prerelease separada y fija esa misma etiqueta en ambas compilaciones mediante `-X main.testReleaseTag=ETIQUETA`.

El gestor consulta GitHub por HTTPS. Para publicar una copia que pueda conectarse desde Windows, el propietario debe registrar una GitHub App privada, habilitar el flujo de dispositivo y elegir **Contents → Read-only**. Instala la GitHub App únicamente en `kaindanin/foundry-server-manager`. GitHub añade el permiso de lectura de metadatos. No hacen falta permisos de escritura, webhook, clave privada ni secreto de cliente. Incluye únicamente su identificador público al compilar mediante `-X main.githubAppClientID=ID_PUBLICO`.

Al pulsar **Buscar actualización** por primera vez, el gestor muestra un código y abre GitHub en el navegador. Tras autorizar el acceso, guarda el token en el Administrador de credenciales de Windows, dentro del perfil del usuario. Si GitHub revoca el token o este caduca, el gestor pide autorización de nuevo. La rama todavía está pendiente del registro autorizado y de una compilación con ese identificador. Los ejecutables ya publicados en 2.1.901 corresponden al flujo anterior y se usan únicamente como destino de la prueba automatizada con HTTPS.

1. Con el permiso del dueño del equipo, descarga **Gestor-Prueba-Inicial.exe** en una carpeta nueva con permiso de escritura. Cierra el gestor habitual desde la bandeja con sus servidores detenidos. La aplicación admite una sola instancia.
2. Abre la copia inicial. Pulsa **Buscar actualización**. Cancela la oferta y comprueba que sigue indicando 2.1.
3. Con una instancia de prueba iniciada, verifica que el botón pide detener los servidores. Detén la instancia y cualquier servidor abierto por fuera.
4. Acepta la oferta. El gestor verifica el tamaño y SHA-256 del ejecutable y sustituye la copia de prueba. Debe volver a abrirse indicando 2.1.901. El mismo botón debe comunicar que ya está al día.
5. Confirma que siguen disponibles la carpeta de servidores y las preferencias. Para volver al gestor habitual, sal de la copia de prueba y abre el ejecutable original.

Las compilaciones normales consultan la última release estable. Solo los dos ejecutables de prueba consultan la etiqueta de prerelease fijada al compilarlos. El activo de actualización debe llamarse Gestor-Foundry.exe e incluir el digest SHA-256 de GitHub.
