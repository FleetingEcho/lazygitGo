## Lo más destacado

Estas son las funciones más útiles. En los capítulos siguientes encontrarás los detalles.

### La historia de solo unas líneas

En el **Editor**, selecciona unas líneas, haz clic derecho y elige **Historial de estas líneas**. Verás solo los commits que las modificaron y qué cambió en cada uno. Así entenderás el porqué del código más rápido que con un blame de todo el archivo.

### Preparar y descartar por línea

Haz clic en los números de línea del diff para preparar, descartar o copiar solo esas líneas. Así podrás separar dos cambios independientes en dos commits.

### Editar dentro del diff

¿Ves un problema al revisar el diff? Corrígelo ahí mismo y pulsa `Cmd/Ctrl+S`.

### Saber de los conflictos antes de fusionar

El diálogo de fusión muestra qué archivos tendrían conflictos sin modificar el árbol de trabajo.

### Commit en la rama equivocada

Haz clic derecho en la rama actual y elige **Mover commits sin publicar a una rama nueva**.

### Deshacer errores

`z` deshace, `Z` rehace. Con el **Diario de seguridad** activo, descartes, resets y rebases guardan puntos de restauración.

### Una paleta para todo

Pulsa `Cmd/Ctrl+Shift+P` para buscar comandos, ramas, commits, archivos y repositorios.

### Buscar en el código cambiado

**Buscar cambios de código** en el filtro del historial encuentra qué commit añadió o quitó un código.

### Parches personalizados

Extrae archivos, bloques o líneas de cualquier commit anterior sin reescribir el historial.

### Avisos sobre secretos y archivos grandes

Una clave, un token, `.env` o un archivo de más de 10 MB se avisa antes del commit.

### Varias cosas a la vez

Los **árboles de trabajo** permiten varias ramas a la vez; las **tareas de agente** dan a cada agente el suyo.

### Git y jj

También puedes trabajar con repositorios jj. Si jj y Git comparten el directorio de trabajo, cambia de uno a otro desde la barra de título.

## Primeros pasos

lazygitGo es un cliente Git de escritorio: historial, diffs y conflictos visuales, y todo se puede hacer con el teclado. Necesita Git instalado.

### Abrir un repositorio

| Para | Haz esto |
| --- | --- |
| Abrir un repositorio local | En Inicio, pulsa **Seleccionar carpeta** o elige un repositorio reciente |
| Otra pestaña | `Cmd/Ctrl+T` |
| Clonar un remoto | **Clonar repositorio** en Inicio, o `C` |
| Abrir una carpeta normal | Ábrela como un repositorio. El **Editor** ofrece la opción **Inicializar Git**. Solo se crea el repositorio si aceptas |
| Trabajar en un Linux remoto | **Conectar por SSH** en Inicio |
| Ver varios repositorios | **Resumen** en Inicio |
| Desde una terminal | `lazygitGo .` o `lazygitGo "path/to/repository"` |

Activa **Retomar mi espacio de trabajo** en **Configuración → Comportamiento** para volver a la última página de cada repositorio con los mismos filtros, la selección y la posición de desplazamiento.

En macOS, si falta el comando `lazygitGo`, ejecuta **Instalar el comando de terminal lazygitGo** en la paleta.

### Tres entradas que conviene recordar

1. **Paleta de comandos** `Cmd/Ctrl+Shift+P`: casi todo está ahí.
2. **Menús contextuales** (teclado: `Shift+F10`): archivos, commits y ramas tienen el suyo.
3. **Lista de atajos** `F1`; `?` muestra solo la página actual.

## La ventana

### Barra de título

Nombre, rama y estado, con botones de paleta, Fetch, Pull, Push, actualizar, editor externo, tema y configuración. Sin remoto, Pull y Push están desactivados; añade uno en la página de ramas.

### Barra lateral

Resumen, Editor, Cambios, Historial, Grafo, Ramas, Stash, Etiquetas, Árboles de trabajo, Submódulos, Reflog, Comparar refs y Pull Request.

- Las teclas `1`–`9` y `0` saltan entre ellas.
- Elige las visibles en **Configuración → Espacio de trabajo → Secciones del espacio de trabajo**. Las **tareas de agente** están ocultas por defecto.

### Barra de estado

- A la izquierda, haz clic en el distintivo de la carpeta para copiar la ruta. Las rutas largas se abrevian. Pasa el puntero por encima para verlas completas. Si falla una operación, haz clic en el resumen del error para ver toda la salida.
- Derecha: uso de recursos y tareas en curso; después terminal, actividad y recuperación, ajustes del alojamiento Git, atajos, documentación (la brújula) y registro de comandos.

Clic derecho para ocultar o restaurar botones.

### Pestañas

Una por repositorio. `Cmd/Ctrl+W` cierra; `Ctrl+Tab` / `Ctrl+Shift+Tab` cambian.

## Paleta de comandos y teclas

### Paleta de comandos

`Cmd/Ctrl+Shift+P`, escribe y pulsa `Enter`. Un comando destructivo solo abre su confirmación. `Ctrl+B` fija un comando.

Usa estos prefijos para buscar otros elementos:

| Prefijo | Busca |
| --- | --- |
| `>` | Solo comandos |
| `@` | Ramas locales y remotas; Enter cambia |
| `#` | Commits por mensaje, hash, autor, rama y ruta, p. ej. `#fix by:alice branch:main` |
| `/` | Archivos cambiados e indexados |
| `~` | Repositorios recientes |
| `!` | Comando de shell en la raíz |

### Teclas generales

| Teclas | Acción |
| --- | --- |
| `p` / `P` | Pull / push |
| `z` / `Z` | Deshacer / rehacer (repositorios Git) |
| `F5` | Actualizar |
| `j` / `k` o flechas | Moverse en una lista |
| `/` | Buscar en la lista |
| `Tab` / `F6` | Entre controles / paneles |
| `Ctrl+,` | Configuración |
| `Ctrl+L` | Registro de comandos |
| `:` | Comando puntual |
| `Esc` | Cerrar o volver |

Mayúscula significa **Shift + letra**. Las teclas siguen al panel con el foco. Cámbialas en **Configuración → Comandos** y en la lista de atajos.

## Hacer commits

Abre **Cambios**: archivos preparados y sin preparar, con el diff al lado.

### El flujo básico

1. `Space` prepara o quita, `a` prepara todo.
2. `c` abre el formulario.
3. `Ctrl+Enter` hace el commit; `A` enmienda el último.
4. `P` publica.

### Solo algunas líneas

Haz clic en los números de línea (Shift para un rango) y **Preparar**. O pulsa `m` para **Seleccionar cambios**: preparar, descartar (con confirmación) o copiar como parche.

### Editar en el diff

Haz clic en el lado nuevo de un diff sin preparar. `Cmd/Ctrl+S` guarda, `Esc` sale.

### Otras acciones

| Teclas | Acción |
| --- | --- |
| `d` | Descartar cambios del archivo |
| `s` | Guardar en stash |
| `i` / `I` | Añadir a `.gitignore` / excluir en local |
| `b` | Blame |
| `e` | Abrir en el editor integrado |
| `y` / `Y` | Copiar ruta relativa / absoluta |
| `r` / `R` | Marcar revisado / siguiente sin revisar |
| `Alt+J` / `Alt+K` | Archivo siguiente / anterior |
| `Ctrl+I` / `M` | Aplicar parche / parche de correo |

Al marcar varios archivos aparece la barra de lote.

Si hay algo que parece una clave, `.env` o un archivo de más de 10 MB, se pregunta antes del commit.

## Historial y grafo

- **Historial**: commits de la rama actual, con archivos y diffs.
- **Grafo**: el árbol de ramas, de la actual o de todas.

Los archivos que abres quedan como pestañas sobre el diff: un clic muestra la vista previa y un doble clic la conserva. **Modo zen**, el botón de arriba a la derecha del diff, lo muestra solo en una ventana grande. Desactiva **Configuración → Comportamiento → Mostrar pestañas sobre los diffs** para tener más espacio.

Filtra por mensaje, autor, rama y ruta. Guarda las combinaciones que uses a menudo en **Filtros guardados**. Con **Buscar cambios de código** puedes buscar directamente en el código añadido o eliminado.

### Reescribir la historia

Elige un commit y pulsa una tecla, o usa su menú. Todo se confirma antes.

| Teclas | Acción |
| --- | --- |
| `r` | Cambiar el mensaje |
| `e` | Pausar en el commit, editar y **Continuar** |
| `s` / `f` | Squash / fixup en el anterior |
| `F` / `S` | Crear fixup / aplicar fixups |
| `d` | Eliminar |
| `Ctrl+J` / `Ctrl+K` | Reordenar |
| `t` | Revert |
| `C` y luego `V` | Copiar commits y hacer cherry-pick |
| `n` / `T` | Rama / etiqueta desde aquí |
| `Space` | Cambiar a este commit |
| `y` | Copiar el hash |

Selecciona varios con casillas o `Ctrl+Space` y usa **Acciones en lote**. Reescribir exige commits consecutivos de la rama actual.

### Bisect

Haz clic derecho en un commit que presente el problema e indica una revisión en la que todo funcione. Tras probar cada commit, elige **Bueno** (`g`), **Malo** (`b`) u **Omitir** (`k`). Pulsa `R` para terminar y volver a la revisión inicial.

Para automatizar las pruebas, escribe un comando en **Comando de prueba** y pulsa **Ejecutar pruebas**. El código de salida 0 indica que el commit es bueno, del 1 al 124 que es malo y el 125 que se debe omitir. Cualquier otro código detiene las pruebas. Usa solo comandos de confianza, ya que se ejecutan en la raíz del repositorio al cambiar de revisión.

### Parche personalizado

`Ctrl+B` sobre un commit o archivo histórico lo añade; `B` lo revisa. Expórtalo, aplícalo o envíalo a otro árbol de trabajo.

### Comparar dos revisiones

Abre **Comparar refs** (o `W`) y elige dos ramas, etiquetas o commits.

### Historia de archivos y líneas

El menú de un archivo ofrece historial y blame. En el editor, selecciona líneas y elige **Historial de estas líneas**.

## Ramas, remotos y etiquetas

### Ramas

| Teclas | Acción |
| --- | --- |
| `Space` | Cambiar de rama |
| `n` | Rama nueva |
| `M` | Fusionar en la actual |
| `r` | Rebase de la actual sobre ella |
| `f` / `F` | Fast-forward / forzar checkout |
| `R` | Renombrar |
| `d` | Eliminar |
| `u` | Quitar upstream |
| `Shift+G` | Abrir su pull request en el navegador |

Se puede fusionar por defecto, solo fast-forward, con commit de fusión o squash. Antes de confirmar se indican los conflictos (Git 2.38 o superior).

El menú contextual de una rama ofrece otras opciones.

- Si hiciste un commit en la rama equivocada, elige **Mover commits sin publicar a una rama nueva** en la rama actual.
- **Hacer rebase sobre el último commit (con copia de seguridad)** guarda una copia de la rama actual y la actualiza a partir de su rama base.
- **Copia de seguridad** crea una copia de la rama con otro nombre sin cambiar de rama.

En la parte superior de la lista, **Seleccionar varias ramas** permite eliminar varias ramas locales o remotas a la vez. Con **Sincronizar la pila de ramas** puedes revisar y actualizar en conjunto las ramas apiladas. Si desaparece una rama de seguimiento, aparece **Eliminar ramas cuyo upstream ya no existe**.

### Remotos

En **Ramas**, usa el botón junto a **Remoto** para añadir un remoto. En el menú `⋯` puedes obtener los cambios de cada remoto, editarlo, abrirlo o eliminarlo.

En una rama remota, pulsa `Space` y confirma para pasar al estado de HEAD separado. Si quieres trabajar en una rama local, elige **Hacer fetch y cambiar de rama** en el menú. Pulsa `u` para establecer la rama remota como upstream.

La aplicación hace fetch en segundo plano; ajústalo en **Configuración → Comportamiento**.

### Etiquetas

`n` crea, `d` elimina, `P` publica la elegida, `A` todas. Admite selección múltiple.

## Stash, árboles de trabajo y submódulos

### Stash

`s` en Cambios. En **Stash**: `Space` aplica, `g` hace pop, `d` descarta, `r` renombra.

### Árboles de trabajo

Varias copias de un repositorio para trabajar en ramas en paralelo.

`n` nuevo, `Space` abrir, `e` editor externo, `t` terminal, `m` mover, `l` bloquear, `r` reparar, `p` podar, `d` quitar, `Shift+D` forzar (se confirma aparte; revisa la ruta y los cambios sin commit).

**Enviar archivo al worktree** copia un cambio a otro árbol, comprobando conflictos antes de escribir.

### Submódulos

`n` añade, `u` actualiza, `d` elimina.

## Resolver conflictos

Cuando una fusión, rebase o cherry-pick choca:

1. Abre el archivo en **Cambios**.
2. En cada bloque toma el actual, el entrante o ambos, compara con la base o edita.
3. Prepara cada archivo resuelto.
4. Pulsa **Continuar**, o **Abortar**.

| Teclas | Acción |
| --- | --- |
| `F7` / `Shift+F7` | Conflicto siguiente / anterior |
| `Alt+1` / `Alt+2` | Actual / ancestro |
| `Alt+3` / `Alt+4` | Entrante / ambos |
| `Alt+Z` | Deshacer la última elección |

El estilo de los botones se elige en **Configuración → Comportamiento**.

## Deshacer y recuperar

- **Deshacer / rehacer**. Pulsa `z` para deshacer la última operación de Git que lo permita y `Z` para rehacerla. En jj, usa **Deshacer** y **Rehacer** en el **Registro de operaciones**.
- **Reflog**: ver estados anteriores y crear rama, cambiar o resetear.
- **Diario de seguridad**: puntos de restauración de commits, fusiones, descartes y resets. Desactivado por defecto; actívalo en **Actividad y recuperación** o en Configuración.

Si el repositorio cambió desde entonces, no se deshace.

El **registro de comandos** (`Ctrl+L`) guarda cada comando Git. El **centro de actividad** (`Cmd/Ctrl+Shift+A`) reúne todos los repositorios.

## Pull requests

GitHub, GitLab, Bitbucket y Gitea / Forgejo, incluidos servidores propios.

1. En **Configuración del alojamiento de Git** (barra de estado) indica servidor, proyecto y token. El token se guarda en el llavero; también sirve tu sesión de `gh` / `glab`.
2. En **Pull Request** filtra y lee conversación, diffs y comprobaciones.
3. `Shift+G` en una rama abre su solicitud en el navegador.

Dentro de la aplicación sirven sobre todo para leer y revisar.

## Jujutsu (jj)

Funciona con repositorios solo `.jj` y compartidos con `.git`. Instala jj antes.

### Cambiar entre jj y Git

En un repositorio donde conviven Git y jj, el distintivo **Jujutsu-repo** de la barra de título indica que estás usando jj. Elige **Abrir con Git** en su menú. El distintivo cambiará a **Git-repo** y podrás usarlo para volver a jj. La aplicación recuerda tu elección para cada repositorio. Los repositorios que solo tienen `.jj` siempre usan jj.

### Trabajo diario

- **Cambios** muestra el commit de la copia de trabajo `@`. No hay área de preparación. Con **Editar descripción** puedes modificar la descripción. **Commit** finaliza el cambio actual e inicia uno nuevo.
- Usa **Seleccionar cambios**, encima de la vista de diferencias, para mover bloques o líneas al cambio padre, separarlos en un cambio nuevo o descartarlos.
- En el menú de un commit, **Reescribir cambio** ofrece opciones como rebase, squash, split, abandon, duplicate y absorb.
- **Marcadores** sustituye a Ramas y **Registro de operaciones** a Reflog. Desde el registro puedes deshacer y rehacer operaciones.
- Para publicar, crea o mueve un marcador, elige **Enviar marcador**, revisa el resultado de la simulación y confirma el envío.

El menú de la insignia también permite gestionar los espacios de trabajo y las rutas de inclusión parcial, y consultar los diagnósticos de jj. Para añadir jj a un repositorio Git, ejecuta **Configurar jj aquí** desde la paleta de comandos.

## Editor y búsqueda

### Editor

- `Cmd/Ctrl+P` apertura rápida, `Cmd/Ctrl+S` guardar, `Cmd/Ctrl+W` cerrar la pestaña.
- Resaltado, servidores de lenguaje (**Configuración → LSP**), blame y Markdown.
- Clic derecho en el árbol para crear, renombrar o eliminar; arrastra para mover.
- **Dar formato al documento** en el menú del código; `Cmd/Ctrl+Alt+C` copia una referencia de línea.

### Buscar en el proyecto

`Cmd/Ctrl+Shift+F`, con mayúsculas, palabra completa, expresiones regulares y carpetas. Los repositorios locales se indexan con Zoekt; se desactiva en **Configuración → Editor**.

## Terminal y SSH

### Terminal

`` Ctrl+` `` o el botón de estado. Se acopla abajo, izquierda, derecha o arriba, con pestañas y divisiones; `Ctrl+F` busca. Sigue ejecutándose oculta.

### Espacios SSH

Añade un perfil con **Conectar por SSH**: ssh-agent, clave privada o contraseña. Git, archivos, búsqueda y terminales corren en el host remoto. Una clave de host nueva debe confirmarse.

## Tareas de agente

Cada agente de programación con su propio árbol de trabajo.

1. Muéstralas en **Configuración → Espacio de trabajo → Secciones del espacio de trabajo**.
2. `n` crea, `r` inicia o reanuda, `o` abre su árbol.
3. Revisa los cambios en la aplicación.

Hay una CLI y RPC locales para automatizar.

## Resumen

### Resumen del repositorio

La primera página: pendientes, estado, colaboradores, mapa de calor, cambios de código y salud de las ramas.

### Varios repositorios

**Resumen** en Inicio muestra los commits recientes de varios a la vez. Solo lee.

## Configuración

`Ctrl+,` o el botón de la barra de título.

| Página | Contenido |
| --- | --- |
| Apariencia | Tema, color, idioma, fondo de Inicio |
| Tipografía | Fuentes, tamaños, espaciado |
| Comportamiento | Diffs, fetch automático, atajos |
| Editor | Integrado o externo |
| LSP | Servidores de lenguaje |
| Espacio de trabajo | Páginas, botones, terminal, página inicial |
| Caché | Índices y avatares |
| Comandos | Comandos propios |
| Perfiles SSH | Conexiones |
| Actualizaciones | Versión |

Los **Comandos personalizados** admiten `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` y atajos.

Si un repositorio grande va lento, ejecuta **Optimizar el rendimiento del repositorio**.

## Preguntas frecuentes

**¿Por qué falló una acción?** Haz clic en la línea roja o abre el registro con `Ctrl+L`.

**¿Un atajo no responde?** Comprueba que no haya un campo de texto activo, pulsa `?` y revisa que los atajos estén activados.

**¿Falta una página o un botón?** Restáuralo en **Configuración → Espacio de trabajo**.

**¿La página de Pull Request pide configuración?** No es un error: configura una cuenta.

**¿macOS dice que la app está dañada?** Aún no está notarizada. Muévela a Aplicaciones y elige **Abrir de todos modos** en **Ajustes del Sistema → Privacidad y seguridad**.
