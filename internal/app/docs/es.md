## Lo más destacado

Las funciones que merece la pena recordar, con dónde encontrar cada una.

### La historia de solo unas líneas

En el **Editor**, selecciona unas líneas (o pon el cursor en una), haz clic derecho y elige **Historial de estas líneas**. Se listan solo los commits que las cambiaron, del más nuevo al más antiguo, cada uno con su cambio; **Mostrar en el historial** abre el commit. Guarda antes el archivo.

### Preparar y descartar por línea

Haz clic en los números de línea de un diff para preparar, descartar o copiar solo esas líneas. Pulsa `m` para **Seleccionar cambios** bloque a bloque. Dos ediciones mezcladas en un archivo acaban en dos commits limpios.

### Editar dentro del diff

¿Ves un problema al revisar? Haz clic en el código nuevo, corrígelo y pulsa `Cmd/Ctrl+S`.

### Saber de los conflictos antes de fusionar

El diálogo de fusión dice si es posible un fast-forward y qué archivos entrarían en conflicto, sin tocar el árbol de trabajo.

### Commit en la rama equivocada

Clic derecho en la rama actual, **Mover commits sin publicar a una rama nueva**.

### Deshacer errores

`z` deshace, `Z` rehace. Con el **Diario de seguridad** activo, descartes, resets y rebases guardan puntos de restauración.

### Una paleta para todo

`Cmd/Ctrl+Shift+P`: `@` ramas, `#` commits (`#fix by:alice path:src`), `/` archivos, `~` repositorios, `!` comandos.

### Buscar en el código cambiado

**Buscar cambios de código** en el filtro del historial encuentra qué commit añadió o quitó un código.

### Parches personalizados

Elige archivos, bloques o líneas de commits antiguos (`Ctrl+B` añade, `B` revisa) y aplícalos aquí o en otro árbol de trabajo, sin reescribir la historia.

### Secretos y archivos enormes, detenidos

Una clave, un token, `.env` o un archivo de más de 10 MB se avisa antes del commit.

### Varias cosas a la vez

Los **árboles de trabajo** permiten varias ramas a la vez; las **tareas de agente** dan a cada agente el suyo.

### Git y jj

Los repositorios jj se leen y se escriben; los compartidos cambian entre jj y Git desde la insignia del título.

## Primeros pasos

lazygitGo es un cliente Git de escritorio: historial, diffs y conflictos visuales, y todo se puede hacer con el teclado. Necesita Git instalado.

### Abrir un repositorio

| Para | Haz esto |
| --- | --- |
| Abrir un repositorio local | Búscalo en Inicio o elige uno reciente |
| Otra pestaña | `Cmd/Ctrl+T` |
| Clonar un remoto | **Clonar repositorio** en Inicio, o `C` |
| Abrir una carpeta normal | Cambia el modo de apertura a **Editor**. No se ejecuta `git init` |
| Trabajar en un Linux remoto | **Conectar por SSH** en Inicio |
| Ver varios repositorios | **Resumen** en Inicio |
| Desde una terminal | `lazygitGo .` o `lazygitGo "ruta"` |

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

- Izquierda: insignia de la carpeta (pasa el ratón para ver la ruta, clic para copiar). Un fallo muestra una línea; haz clic para ver la salida.
- Derecha: uso de recursos y tareas en curso; después terminal, actividad y recuperación, ajustes del alojamiento Git, atajos, documentación (la brújula) y registro de comandos.

Clic derecho para ocultar o restaurar botones.

### Pestañas

Una por repositorio. `Cmd/Ctrl+W` cierra; `Ctrl+Tab` / `Ctrl+Shift+Tab` cambian.

## Paleta de comandos y teclas

### Paleta de comandos

`Cmd/Ctrl+Shift+P`, escribe y pulsa `Enter`. Un comando destructivo solo abre su confirmación. `Ctrl+B` fija un comando.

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
| `z` / `Z` | Deshacer / rehacer |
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

El filtro admite mensaje, autor, rama y ruta. **Buscar cambios de código** busca en el código modificado.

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

Clic derecho en un commit malo, indica una revisión buena y marca cada prueba **Bueno** (`g`), **Malo** (`b`) u **Omitir** (`k`); `R` termina.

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

**Mover commits sin publicar a una rama nueva** arregla un commit en la rama equivocada.

### Remotos

Añadir (`n`), fetch (`f`), editar (`e`), quitar (`d`), abrir en el navegador (`o`), copiar URL (`c`). En una rama remota, `Space` la activa y `u` la fija como upstream.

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

- **Deshacer / rehacer**: `z` / `Z`.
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

La insignia **Jujutsu-repo** indica que se usa jj. En un repositorio compartido elige **Abrir con Git**; pasa a **Git-repo**, desde donde se vuelve. Se recuerda por repositorio.

### Trabajo diario

- **Cambios** muestra el commit de trabajo `@`; no hay área de preparación. **Editar descripción** y **Commit**.
- **Seleccionar cambios** mueve bloques o líneas al padre, los separa o descarta.
- **Reescribir cambio**: rebase, squash, split, abandon, duplicate, absorb y más.
- **Marcadores** sustituye a Ramas y **Registro de operaciones** a Reflog, con deshacer y rehacer.
- Para publicar, crea o mueve un marcador, **Enviar marcador** y confirma el dry-run.

El menú de la insignia gestiona espacios de trabajo, rutas sparse y diagnósticos. Para añadir jj, ejecuta **Configurar jj aquí**.

## Editor y búsqueda

### Editor

- `Ctrl+P` apertura rápida, `Cmd/Ctrl+S` guardar, `Ctrl+W` cerrar la pestaña.
- Resaltado, servidores de lenguaje (**Configuración → LSP**), blame y Markdown.
- Clic derecho en el árbol para crear, renombrar o eliminar; arrastra para mover.
- **Dar formato al documento** en el menú del código; `Cmd/Ctrl+Alt+C` copia una referencia de línea.

### Buscar en el proyecto

`Ctrl+Shift+F`, con mayúsculas, palabra completa, expresiones regulares y carpetas. Los repositorios locales se indexan con Zoekt; se desactiva en **Configuración → Editor**.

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

Los **comandos propios** admiten `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` y atajos.

Si un repositorio grande va lento, ejecuta **Optimizar el rendimiento del repositorio**.

## Preguntas frecuentes

**¿Por qué falló una acción?** Haz clic en la línea roja o abre el registro con `Ctrl+L`.

**¿Un atajo no responde?** Comprueba que no haya un campo de texto activo, pulsa `?` y revisa que los atajos estén activados.

**¿Falta una página o un botón?** Restáuralo en **Configuración → Espacio de trabajo**.

**¿La página de Pull Request pide configuración?** No es un error: configura una cuenta.

**¿macOS dice que la app está dañada?** Aún no está notarizada. Muévela a Aplicaciones y elige **Abrir de todos modos** en **Ajustes del Sistema → Privacidad y seguridad**.
