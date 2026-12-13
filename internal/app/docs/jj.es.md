## Primeros pasos

### En qué se diferencia de Git

| En Git | En jj |
| --- | --- |
| Se preparan los archivos y después se confirman. | No hay área de preparación. La copia de trabajo ya es un cambio, marcado **@**. |
| Las ramas avanzan solas. | Los **marcadores** se quedan donde los dejas hasta que los mueves. |
| Reflog | **Registro de operaciones**: cualquier operación se puede deshacer. |
| Hash del commit | Un **ID de cambio** que no varía al reescribir el cambio. |

La insignia **Jujutsu-repo** de la barra de título indica que jj lee el repositorio. Instala jj antes.

### Una sesión típica

1. Edita archivos. Aparecen en **Cambios**; jj ya los ha registrado en **@**.
2. Escribe lo que estás haciendo y pulsa **Editar descripción** (`jj describe`).
3. Al terminar, pulsa **Commit** (`jj commit`). Encima empieza un cambio vacío.
4. En **Marcadores**, haz clic derecho en tu marcador y elige **Avanzar el marcador a @**.
5. Vuelve a hacer clic derecho, elige **Enviar marcador** y el remoto.

¿Te arrepientes? Abre **Registro de operaciones** y pulsa **Deshacer**.

## Trabajar en un cambio

### Describir y confirmar

**Cambios** muestra el cambio de la copia de trabajo. La descripción puede tener cuerpo.

- **Editar descripción** la actualiza y sigues en el mismo cambio.
- **Commit** termina el cambio y empieza otro.
- Para terminar solo un archivo, haz clic derecho y elige **Confirmar solo este archivo**. El resto pasa al cambio siguiente.

Si la copia de trabajo cambia mientras tienes un borrador, elige **Usar el borrador para el cambio actual** o **Restablecer**.

### Mover, separar o descartar una parte

Abre la diferencia de un archivo, pulsa **Seleccionar cambios** y elige un bloque o algunas líneas:

- **Mover al padre** las pone en el cambio de abajo (`jj squash`).
- **Separar en un cambio nuevo** crea un cambio con su propia descripción (`jj split`).
- **Descartar de este cambio** las elimina. El registro de operaciones las recupera.

No está disponible para archivos renombrados o en conflicto, ni por SSH.

### Empezar o editar otro cambio

Haz clic derecho en un commit de **Historial** o **Grafo**:

- **Crear cambio encima** (`jj new`)
- **Editar este cambio** lo convierte en la copia de trabajo (`jj edit`)
- **Editar descripción**
- **Insertar cambio antes** o **Insertar cambio después** en medio de una cadena

## Reescribir la historia

### Reescribir cambio

Haz clic derecho en un commit y abre **Reescribir cambio**. Cada opción muestra lo que tocará antes de confirmar.

| Acción | Qué hace |
| --- | --- |
| **Rebase del cambio** | Lo mueve sobre otro cambio; **Mover también los descendientes** lleva lo que hay encima. |
| **Fusionar con el padre** | Lo une al cambio de abajo. |
| **Dividir cambio** | Lo divide en dos, por archivos. |
| **Restaurar archivos del padre** | Devuelve los archivos elegidos a la versión del padre. |
| **Abandonar cambio** | Lo elimina. Sus descendientes pasan al padre. |
| **Duplicar cambio** | Lo copia. |
| **Absorber en los ancestros** | Lleva cada edición al cambio que escribió esas líneas por última vez. |
| **Simplificar padres** | Quita padres redundantes de una fusión. |

**Historial de evolución** enumera las versiones anteriores. Los cambios inmutables no se pueden reescribir.

### Paralelizar

Selecciona varios commits y elige **Acciones en lote → Paralelizar** para que sean hermanos en vez de una cadena.

### Deshacer y volver atrás

**Registro de operaciones** sustituye al reflog. Selecciona una fila para ver el repositorio en ese momento.

- **Deshacer** y **Rehacer** recorren las últimas operaciones.
- Haz clic derecho en una operación y elige **Revertir esta operación** para deshacer solo lo que hizo.
- **Restaurar el repositorio a este punto** devuelve todo a ese momento.

## Marcadores y compartir

### Traer lo que hicieron otros

Pulsa **Fetch** (`jj git fetch`). En un marcador remoto, clic derecho: **Seguir marcador** o **Dejar de seguir el marcador**.

### Mover y enviar un marcador

- En un commit: **Crear marcador** o **Mover marcador aquí**.
- En un marcador: **Avanzar el marcador a @** o **Mover marcador a @**.
- Para publicar: clic derecho, **Enviar marcador** y el remoto. El diálogo muestra primero la simulación; revisa los commits que se añaden o se pierden.

Un marcador en conflicto ofrece **Elegir destino del marcador**.

### Eliminar u olvidar

- **Eliminar marcador** borra también el remoto seguido en el siguiente envío.
- **Olvidar marcador** solo lo quita en local.
- **Renombrar marcador** cambia su nombre.

## Conflictos

### Resolver un cambio en conflicto

jj guarda los conflictos dentro del cambio en lugar de detenerse, así que puedes seguir y resolverlos después. Los archivos en conflicto aparecen marcados en **Cambios**. Con clic derecho puedes editar los marcadores de conflicto, quedarte con un lado o ejecutar la herramienta de `ui.merge-editor`.

## Espacios de trabajo y archivos

### Espacios de trabajo

La insignia **Jujutsu-repo** abre un menú: **Añadir espacio de trabajo**, **Abrir en una pestaña nueva**, **Olvidar espacio de trabajo** (los archivos se quedan en disco). Si otro espacio reescribió tu cambio, elige **Actualizar copia de trabajo obsoleta**.

### Archivos

- **Rutas dispersas**, en el menú de la insignia, elige qué conserva la copia de trabajo.
- **Dejar de rastrear** sirve para archivos que una regla de ignorados cubre.
- **Seguir el archivo** en un archivo ignorado del **Editor** empieza a rastrearlo.
- Un **aviso de jj** significa que jj omitió un archivo, por ejemplo uno nuevo muy grande. El commit puede salir bien sin él.

## Git y jj juntos

### Cambiar de uno a otro

En un repositorio con `.jj` y `.git`, elige **Abrir con Git** en el menú de la insignia; pasa a ser **Git-repo**, desde donde se vuelve. jj deja HEAD desacoplado: cambia a una rama antes de confirmar con Git y resuelve en jj los conflictos de jj. Un repositorio solo con `.jj` siempre usa jj.

### Activar jj en un repositorio Git

Ejecuta **Configurar jj aquí** desde la paleta de comandos, o elige jj al clonar.

### Qué cambia aquí

**Stash**, **Árboles de trabajo**, **Submódulos** y **Pull Request** se ocultan, y las escrituras de ramas e índice de Git se desactivan. Las etiquetas siguen funcionando. Por SSH, solo los repositorios que también tienen `.git` se abren con jj. **Diagnóstico de jj**, en el menú de la insignia, muestra la versión y los ajustes necesarios.
