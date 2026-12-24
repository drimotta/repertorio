/**
 * RepertorioI18n — Lightweight client-side i18n catalog and DOM translator
 * supporting Brazilian Portuguese (pt-BR, default), English (en), and Spanish (es).
 */
(function (global, document) {
  "use strict";

  const STORAGE_KEY = "repertorio.lang";
  const SUPPORTED = ["pt-BR", "en", "es"];

  const CATALOG = {
    "pt-BR": {
      "app.title": "Repertório",
      "composer.add_prompt": "Adicionar música...",
      "composer.name_placeholder": "Nome da música...",
      "composer.key_placeholder": "Tom",
      "table.name": "Nome",
      "table.duration": "Duração",
      "table.key": "Tom",
      "footer.hint": "Clique em um campo para editar · Arraste para reordenar",
      "song.invalid_duration": "Use o formato MM:SS para a duração (ex: 04:20).",
      "song.invalid_field": "Campo inválido.",
      "song.invalid_key": "Selecione um tom válido da lista (maiores e menores).",
      "song.name_empty": "O nome da música não pode ficar vazio.",
      "song.name_required": "Informe o nome da música.",
      "song.not_found": "Música não encontrada.",
      "toast.undo": "Desfazer",
      "login.title": "Entrar",
      "login.email": "E-mail",
      "login.password": "Senha",
      "login.submit": "Entrar",
      "login.forgot_password": "Esqueceu sua senha?",
      "recovery.title": "Recuperar senha",
      "recovery.description": "Informe seu e-mail para receber um link de redefinição de senha.",
      "recovery.submit": "Enviar link de recuperação",
      "recovery.back_to_login": "Voltar para o login",
      "recovery.sent": "Se o e-mail estiver cadastrado, enviaremos um link de recuperação em instantes.",
      "recovery.rate_limited": "Muitas tentativas. Aguarde alguns minutos e tente novamente.",
      "recovery.reset_title": "Definir nova senha",
      "recovery.new_password": "Nova senha",
      "recovery.confirm_password": "Confirmar nova senha",
      "recovery.reset_submit": "Salvar nova senha",
      "recovery.reset_success": "Senha redefinida com sucesso. Você já pode entrar com a nova senha.",
      "recovery.invalid_token": "Este link de recuperação é inválido ou expirou.",
      "recovery.request_new_link": "Solicitar novo link",
      "recovery.password_mismatch": "As senhas não conferem.",
      "recovery.password_too_short": "A senha deve ter pelo menos 8 caracteres.",
      "details.title": "Detalhes",
      "details.back": "← Repertório",
      "details.save": "Salvar",
      "details.cover": "Cover?",
      "details.lyrics": "Letra",
      "details.notes": "Anotações",
      "details.attachments": "Links e arquivos",
      "details.tab_sheet": "tab/partitura",
      "details.recording": "gravação",
      "details.ideas": "ideias",
      "admin.actions": "Ações",
      "admin.add": "Adicionar",
      "admin.admin_badge": "Admin",
      "admin.administrator": "Administrador",
      "admin.all": "Todos",
      "admin.all_bands": "Todas as bandas",
      "admin.all_users_joined": "Todos os usuários já participam",
      "admin.back": "Voltar ao Repertório",
      "admin.band": "Banda",
      "admin.band_created": "Banda criada.",
      "admin.band_deleted": "Banda excluída.",
      "admin.band_name": "Nome da banda",
      "admin.band_owner_opt": "Proprietário inicial",
      "admin.band_updated": "Banda atualizada.",
      "admin.bands": "Bandas",
      "admin.bands_empty": "Nenhuma banda cadastrada.",
      "admin.bands_not_found": "Nenhuma banda encontrada.",
      "admin.bands_subtitle": "Crie, renomeie ou exclua bandas e gerencie seus membros.",
      "admin.cancel": "Cancelar",
      "admin.close": "Fechar",
      "admin.confirm_delete_band": "Excluir a banda \"{name}\"? Todas as músicas vinculadas a esta banda também serão excluídas.",
      "admin.confirm_delete_song": "Excluir a música \"{name}\" permanentemente?",
      "admin.confirm_delete_title": "Confirmar exclusão",
      "admin.confirm_delete_user": "Excluir o usuário \"{name}\" ({email})? As sessões e vínculos com bandas também serão removidos.",
      "admin.cover": "Cover",
      "admin.cover_artist": "Artista original (se cover)",
      "admin.cover_desc": "Marque se a faixa não for autoral.",
      "admin.cover_song": "Música cover",
      "admin.created_at": "Criado em",
      "admin.created_at_f": "Criada em",
      "admin.delete": "Excluir",
      "admin.delete_band": "Excluir banda",
      "admin.delete_self": "Não é possível excluir sua própria conta",
      "admin.delete_song": "Excluir música",
      "admin.delete_user": "Excluir usuário",
      "admin.duration_label": "Duração (MM:SS)",
      "admin.edit": "Editar",
      "admin.edit_band": "Editar banda",
      "admin.edit_song": "Editar música",
      "admin.edit_user": "Editar usuário",
      "admin.email": "E-mail",
      "admin.invite_any_band": "Nova banda ou artista solo",
      "admin.invite_band_none": "Nenhuma (nova banda ou artista solo)",
      "admin.invite_create": "Criar",
      "admin.invite_link": "Link do convite",
      "admin.invite_title": "Criar convite",
      "admin.is_admin_desc": "Permite acesso completo a este painel (/admin).",
      "admin.key": "Tom",
      "admin.load_failed": "Falha ao carregar dados.",
      "admin.logout": "Sair",
      "admin.maintenance": "Manutenção",
      "admin.make_member": "Tornar membro",
      "admin.make_owner": "Tornar proprietário",
      "admin.member": "Membro",
      "admin.member_added": "Membro adicionado.",
      "admin.member_count": "{count} membro(s)",
      "admin.member_removed": "Membro removido.",
      "admin.members": "Membros",
      "admin.members_empty": "Esta banda ainda não possui membros.",
      "admin.members_subtitle": "Adicione, altere o papel ou remova participantes desta banda.",
      "admin.members_title": "Membros da banda",
      "admin.name": "Nome",
      "admin.new_band": "Nova banda",
      "admin.new_song": "Nova música",
      "admin.new_user": "Novo usuário",
      "admin.no_band": "Sem banda",
      "admin.none": "Nenhum",
      "admin.optional": "(opcional)",
      "admin.original": "Autoral",
      "admin.overview": "Visão Geral",
      "admin.overview_subtitle": "Resumo das entidades e manutenção do Repertório.",
      "admin.owner": "Proprietário",
      "admin.password": "Senha",
      "admin.password_hint": "Deixe em branco para manter a senha atual.",
      "admin.phone": "Telefone",
      "admin.recent_bands": "Bandas recentes",
      "admin.recent_users": "Usuários recentes",
      "admin.refresh": "Atualizar",
      "admin.refreshed": "Dados atualizados.",
      "admin.regular_users": "Usuários",
      "admin.remove_member": "Remover membro",
      "admin.role": "Papel",
      "admin.role_updated": "Papel atualizado.",
      "admin.save": "Salvar",
      "admin.search_bands": "Filtrar bandas por nome...",
      "admin.search_songs": "Filtrar por música, banda, tom ou artista...",
      "admin.search_users": "Filtrar por nome, e-mail ou telefone...",
      "admin.server_error": "Erro ao comunicar com o servidor.",
      "admin.sessions": "Sessões Ativas",
      "admin.sessions_meta": "Tokens válidos agora",
      "admin.song_count": "{count} música(s)",
      "admin.song_created": "Música criada.",
      "admin.song_deleted": "Música excluída.",
      "admin.song_needs_band": "Crie uma banda antes de adicionar músicas",
      "admin.song_updated": "Música atualizada.",
      "admin.songs": "Músicas",
      "admin.songs_meta": "Itens no repertório",
      "admin.songs_not_found": "Nenhuma música encontrada.",
      "admin.songs_subtitle": "Manutenção global do repertório e vínculo com bandas.",
      "admin.stat_admins": "administrador(es)",
      "admin.stat_bands_meta": "Grupos cadastrados",
      "admin.tuning": "Afinação",
      "admin.type": "Tipo",
      "admin.user": "Usuário",
      "admin.user_created": "Usuário criado.",
      "admin.user_deleted": "Usuário excluído.",
      "admin.user_updated": "Usuário atualizado.",
      "admin.users": "Usuários",
      "admin.users_empty": "Nenhum usuário cadastrado.",
      "admin.users_not_found": "Nenhum usuário encontrado.",
      "admin.users_subtitle": "Gerencie contas, permissões de administrador e redefinição de senhas.",
      "admin.view_all": "Ver todos →",
      "admin.view_all_f": "Ver todas →",
      "admin.you": "você",
      "invite.band_mate": "Convidar membro",
      "invite.copied": "Copiado!",
      "invite.error": "Erro",
      "nav.menu": "Menu",
      "nav.band": "Banda",
      "nav.admin": "Administração",
      "nav.current_band": "Banda atual",
      "band.subtitle": "Integrantes, instrumentos e convites da banda.",
      "band.rename": "Renomear banda",
      "band.members": "Integrantes",
      "band.name": "Nome",
      "band.stage_name": "Nome artístico",
      "band.instrument": "Instrumento",
      "band.role": "Papel",
      "band.role_owner": "Proprietário",
      "band.role_member": "Membro",
      "band.contact": "Contato",
      "band.you": "você",
      "band.edit": "Editar",
      "band.edit_member": "Editar integrante",
      "band.remove": "Remover",
      "band.remove_title": "Remover integrante",
      "band.remove_confirm": "Esta pessoa perderá o acesso à banda:",
      "band.invites": "Convites pendentes",
      "band.invites_hint": "Cada link vale para uma pessoa, com ou sem conta no Repertório.",
      "band.no_invites": "Nenhum convite pendente.",
      "band.new_invite": "Gerar link de convite",
      "band.copy": "Copiar link",
      "band.revoke": "Revogar",
      "band.expires": "Expira em",
      "band.saved": "Alterações salvas.",
      "band.removed": "Integrante removido.",
      "band.revoked": "Convite revogado.",
      "band.request_failed": "Não foi possível concluir a ação.",
      "band.create_title": "Crie sua banda",
      "band.create_name": "Nome da banda ou artista",
      "band.create_submit": "Criar banda",
      "join.submit": "Entrar na banda",
      "join.have_account": "Já tem conta? Entre para aceitar o convite"
    },
    en: {
      "app.title": "Repertoire",
      "composer.add_prompt": "Add song...",
      "composer.name_placeholder": "Song name...",
      "composer.key_placeholder": "Key",
      "table.name": "Name",
      "table.duration": "Length",
      "table.key": "Key",
      "footer.hint": "Click any field to edit · Drag to reorder",
      "song.invalid_duration": "Use MM:SS format for duration (e.g. 04:20).",
      "song.invalid_field": "Invalid field.",
      "song.invalid_key": "Select a valid key from the list (major and minor).",
      "song.name_empty": "Song name cannot be empty.",
      "song.name_required": "Enter the song name.",
      "song.not_found": "Song not found.",
      "toast.undo": "Undo",
      "login.title": "Sign in",
      "login.email": "Email",
      "login.password": "Password",
      "login.submit": "Sign in",
      "login.forgot_password": "Forgot your password?",
      "recovery.title": "Recover password",
      "recovery.description": "Enter your email to receive a password reset link.",
      "recovery.submit": "Send recovery link",
      "recovery.back_to_login": "Back to sign in",
      "recovery.sent": "If an account with that email exists, we will send a recovery link shortly.",
      "recovery.rate_limited": "Too many requests. Please wait a few minutes and try again.",
      "recovery.reset_title": "Set a new password",
      "recovery.new_password": "New password",
      "recovery.confirm_password": "Confirm new password",
      "recovery.reset_submit": "Save new password",
      "recovery.reset_success": "Password reset successfully. You can now sign in with your new password.",
      "recovery.invalid_token": "This recovery link is invalid or has expired.",
      "recovery.request_new_link": "Request a new link",
      "recovery.password_mismatch": "Passwords do not match.",
      "recovery.password_too_short": "Password must be at least 8 characters.",
      "details.title": "Details",
      "details.back": "← Repertoire",
      "details.save": "Save",
      "details.cover": "Cover?",
      "details.lyrics": "Lyrics",
      "details.notes": "Notes",
      "details.attachments": "Links & files",
      "details.tab_sheet": "tab/sheet",
      "details.recording": "recording",
      "details.ideas": "ideas",
      "admin.actions": "Actions",
      "admin.add": "Add",
      "admin.admin_badge": "Admin",
      "admin.administrator": "Administrator",
      "admin.all": "All",
      "admin.all_bands": "All bands",
      "admin.all_users_joined": "All users are already members",
      "admin.back": "Back to Repertoire",
      "admin.band": "Band",
      "admin.band_created": "Band created.",
      "admin.band_deleted": "Band deleted.",
      "admin.band_name": "Band name",
      "admin.band_owner_opt": "Initial owner",
      "admin.band_updated": "Band updated.",
      "admin.bands": "Bands",
      "admin.bands_empty": "No bands registered.",
      "admin.bands_not_found": "No bands found.",
      "admin.bands_subtitle": "Create, rename, or delete bands and manage their members.",
      "admin.cancel": "Cancel",
      "admin.close": "Close",
      "admin.confirm_delete_band": "Delete the band \"{name}\"? All songs linked to this band will also be deleted.",
      "admin.confirm_delete_song": "Permanently delete the song \"{name}\"?",
      "admin.confirm_delete_title": "Confirm deletion",
      "admin.confirm_delete_user": "Delete the user \"{name}\" ({email})? Their sessions and band memberships will also be removed.",
      "admin.cover": "Cover",
      "admin.cover_artist": "Original artist (if cover)",
      "admin.cover_desc": "Check if this track is not original.",
      "admin.cover_song": "Cover song",
      "admin.created_at": "Created",
      "admin.created_at_f": "Created",
      "admin.delete": "Delete",
      "admin.delete_band": "Delete band",
      "admin.delete_self": "You cannot delete your own account",
      "admin.delete_song": "Delete song",
      "admin.delete_user": "Delete user",
      "admin.duration_label": "Length (MM:SS)",
      "admin.edit": "Edit",
      "admin.edit_band": "Edit band",
      "admin.edit_song": "Edit song",
      "admin.edit_user": "Edit user",
      "admin.email": "Email",
      "admin.invite_any_band": "New band or solo artist",
      "admin.invite_band_none": "None (new band or solo artist)",
      "admin.invite_create": "Create",
      "admin.invite_link": "Invite link",
      "admin.invite_title": "Create invitation",
      "admin.is_admin_desc": "Grants full access to this panel (/admin).",
      "admin.key": "Key",
      "admin.load_failed": "Failed to load data.",
      "admin.logout": "Sign out",
      "admin.maintenance": "Maintenance",
      "admin.make_member": "Make member",
      "admin.make_owner": "Make owner",
      "admin.member": "Member",
      "admin.member_added": "Member added.",
      "admin.member_count": "{count} member(s)",
      "admin.member_removed": "Member removed.",
      "admin.members": "Members",
      "admin.members_empty": "This band has no members yet.",
      "admin.members_subtitle": "Add or remove members of this band, or change their roles.",
      "admin.members_title": "Band members",
      "admin.name": "Name",
      "admin.new_band": "New band",
      "admin.new_song": "New song",
      "admin.new_user": "New user",
      "admin.no_band": "No band",
      "admin.none": "None",
      "admin.optional": "(optional)",
      "admin.original": "Original",
      "admin.overview": "Overview",
      "admin.overview_subtitle": "Summary of Repertoire entities and maintenance.",
      "admin.owner": "Owner",
      "admin.password": "Password",
      "admin.password_hint": "Leave blank to keep the current password.",
      "admin.phone": "Phone",
      "admin.recent_bands": "Recent bands",
      "admin.recent_users": "Recent users",
      "admin.refresh": "Refresh",
      "admin.refreshed": "Data refreshed.",
      "admin.regular_users": "Users",
      "admin.remove_member": "Remove member",
      "admin.role": "Role",
      "admin.role_updated": "Role updated.",
      "admin.save": "Save",
      "admin.search_bands": "Filter bands by name...",
      "admin.search_songs": "Filter by song, band, key, or artist...",
      "admin.search_users": "Filter by name, email, or phone...",
      "admin.server_error": "Could not communicate with the server.",
      "admin.sessions": "Active Sessions",
      "admin.sessions_meta": "Valid tokens now",
      "admin.song_count": "{count} song(s)",
      "admin.song_created": "Song created.",
      "admin.song_deleted": "Song deleted.",
      "admin.song_needs_band": "Create a band before adding songs",
      "admin.song_updated": "Song updated.",
      "admin.songs": "Songs",
      "admin.songs_meta": "Repertoire tracks",
      "admin.songs_not_found": "No songs found.",
      "admin.songs_subtitle": "Global repertoire maintenance and band assignment.",
      "admin.stat_admins": "administrator(s)",
      "admin.stat_bands_meta": "Registered groups",
      "admin.tuning": "Tuning",
      "admin.type": "Type",
      "admin.user": "User",
      "admin.user_created": "User created.",
      "admin.user_deleted": "User deleted.",
      "admin.user_updated": "User updated.",
      "admin.users": "Users",
      "admin.users_empty": "No users registered.",
      "admin.users_not_found": "No users found.",
      "admin.users_subtitle": "Manage accounts, admin privileges, and password resets.",
      "admin.view_all": "View all →",
      "admin.view_all_f": "View all →",
      "admin.you": "you",
      "invite.band_mate": "Invite band mate",
      "invite.copied": "Copied!",
      "invite.error": "Error",
      "nav.menu": "Menu",
      "nav.band": "Band",
      "nav.admin": "Admin panel",
      "nav.current_band": "Current band",
      "band.subtitle": "Band members, instruments, and invitations.",
      "band.rename": "Rename band",
      "band.members": "Members",
      "band.name": "Name",
      "band.stage_name": "Stage name",
      "band.instrument": "Instrument",
      "band.role": "Role",
      "band.role_owner": "Owner",
      "band.role_member": "Member",
      "band.contact": "Contact",
      "band.you": "you",
      "band.edit": "Edit",
      "band.edit_member": "Edit member",
      "band.remove": "Remove",
      "band.remove_title": "Remove member",
      "band.remove_confirm": "This person will lose access to the band:",
      "band.invites": "Pending invitations",
      "band.invites_hint": "Each link works for one person, with or without an existing account.",
      "band.no_invites": "No pending invitations.",
      "band.new_invite": "Create invite link",
      "band.copy": "Copy link",
      "band.revoke": "Revoke",
      "band.expires": "Expires",
      "band.saved": "Changes saved.",
      "band.removed": "Member removed.",
      "band.revoked": "Invitation revoked.",
      "band.request_failed": "Unable to complete the action.",
      "band.create_title": "Create your band",
      "band.create_name": "Band or artist name",
      "band.create_submit": "Create band",
      "join.submit": "Join band",
      "join.have_account": "Already have an account? Sign in to accept"
    },
    es: {
      "app.title": "Repertorio",
      "composer.add_prompt": "Añadir canción...",
      "composer.name_placeholder": "Nombre de la canción...",
      "composer.key_placeholder": "Tono",
      "table.name": "Nombre",
      "table.duration": "Duración",
      "table.key": "Tono",
      "footer.hint": "Haz clic en un campo para editar · Arrastra para reordenar",
      "song.invalid_duration": "Usa el formato MM:SS para la duración (ej: 04:20).",
      "song.invalid_field": "Campo inválido.",
      "song.invalid_key": "Selecciona una tonalidad válida de la lista (mayores y menores).",
      "song.name_empty": "El nombre de la canción no puede estar vacío.",
      "song.name_required": "Introduce el nombre de la canción.",
      "song.not_found": "Canción no encontrada.",
      "toast.undo": "Deshacer",
      "login.title": "Iniciar sesión",
      "login.email": "Correo",
      "login.password": "Contraseña",
      "login.submit": "Entrar",
      "login.forgot_password": "¿Olvidaste tu contraseña?",
      "recovery.title": "Recuperar contraseña",
      "recovery.description": "Introduce tu correo para recibir un enlace para restablecer tu contraseña.",
      "recovery.submit": "Enviar enlace de recuperación",
      "recovery.back_to_login": "Volver a iniciar sesión",
      "recovery.sent": "Si existe una cuenta con ese correo, enviaremos un enlace de recuperación en breve.",
      "recovery.rate_limited": "Demasiados intentos. Espera unos minutos e inténtalo de nuevo.",
      "recovery.reset_title": "Establecer nueva contraseña",
      "recovery.new_password": "Nueva contraseña",
      "recovery.confirm_password": "Confirmar nueva contraseña",
      "recovery.reset_submit": "Guardar nueva contraseña",
      "recovery.reset_success": "Contraseña restablecida con éxito. Ya puedes iniciar sesión con tu nueva contraseña.",
      "recovery.invalid_token": "Este enlace de recuperación no es válido o ha expirado.",
      "recovery.request_new_link": "Solicitar nuevo enlace",
      "recovery.password_mismatch": "Las contraseñas no coinciden.",
      "recovery.password_too_short": "La contraseña debe tener al menos 8 caracteres.",
      "details.title": "Detalles",
      "details.back": "← Repertorio",
      "details.save": "Guardar",
      "details.cover": "¿Cover?",
      "details.lyrics": "Letra",
      "details.notes": "Notas",
      "details.attachments": "Enlaces y archivos",
      "details.tab_sheet": "tab/partitura",
      "details.recording": "grabación",
      "details.ideas": "ideas",
      "admin.actions": "Acciones",
      "admin.add": "Añadir",
      "admin.admin_badge": "Admin",
      "admin.administrator": "Administrador",
      "admin.all": "Todos",
      "admin.all_bands": "Todas las bandas",
      "admin.all_users_joined": "Todos los usuarios ya participan",
      "admin.back": "Volver al Repertorio",
      "admin.band": "Banda",
      "admin.band_created": "Banda creada.",
      "admin.band_deleted": "Banda eliminada.",
      "admin.band_name": "Nombre de la banda",
      "admin.band_owner_opt": "Propietario inicial",
      "admin.band_updated": "Banda actualizada.",
      "admin.bands": "Bandas",
      "admin.bands_empty": "No hay bandas registradas.",
      "admin.bands_not_found": "No se encontraron bandas.",
      "admin.bands_subtitle": "Crea, renombra o elimina bandas y gestiona sus miembros.",
      "admin.cancel": "Cancelar",
      "admin.close": "Cerrar",
      "admin.confirm_delete_band": "¿Eliminar la banda \"{name}\"? Todas las canciones vinculadas a esta banda también se eliminarán.",
      "admin.confirm_delete_song": "¿Eliminar la canción \"{name}\" permanentemente?",
      "admin.confirm_delete_title": "Confirmar eliminación",
      "admin.confirm_delete_user": "¿Eliminar al usuario \"{name}\" ({email})? Sus sesiones y vínculos con bandas también se eliminarán.",
      "admin.cover": "Cover",
      "admin.cover_artist": "Artista original (si es cover)",
      "admin.cover_desc": "Marca si el tema no es original.",
      "admin.cover_song": "Canción cover",
      "admin.created_at": "Creado",
      "admin.created_at_f": "Creada",
      "admin.delete": "Eliminar",
      "admin.delete_band": "Eliminar banda",
      "admin.delete_self": "No puedes eliminar tu propia cuenta",
      "admin.delete_song": "Eliminar canción",
      "admin.delete_user": "Eliminar usuario",
      "admin.duration_label": "Duración (MM:SS)",
      "admin.edit": "Editar",
      "admin.edit_band": "Editar banda",
      "admin.edit_song": "Editar canción",
      "admin.edit_user": "Editar usuario",
      "admin.email": "Correo",
      "admin.invite_any_band": "Nueva banda o artista solista",
      "admin.invite_band_none": "Ninguna (nueva banda o artista solista)",
      "admin.invite_create": "Crear",
      "admin.invite_link": "Enlace de invitación",
      "admin.invite_title": "Crear invitación",
      "admin.is_admin_desc": "Permite acceso completo a este panel (/admin).",
      "admin.key": "Tono",
      "admin.load_failed": "Error al cargar los datos.",
      "admin.logout": "Salir",
      "admin.maintenance": "Mantenimiento",
      "admin.make_member": "Hacer miembro",
      "admin.make_owner": "Hacer propietario",
      "admin.member": "Miembro",
      "admin.member_added": "Miembro añadido.",
      "admin.member_count": "{count} miembro(s)",
      "admin.member_removed": "Miembro eliminado.",
      "admin.members": "Miembros",
      "admin.members_empty": "Esta banda aún no tiene miembros.",
      "admin.members_subtitle": "Añade o elimina miembros de esta banda, o cambia su rol.",
      "admin.members_title": "Miembros de la banda",
      "admin.name": "Nombre",
      "admin.new_band": "Nueva banda",
      "admin.new_song": "Nueva canción",
      "admin.new_user": "Nuevo usuario",
      "admin.no_band": "Sin banda",
      "admin.none": "Ninguno",
      "admin.optional": "(opcional)",
      "admin.original": "Original",
      "admin.overview": "Resumen",
      "admin.overview_subtitle": "Resumen de entidades y mantenimiento de Repertorio.",
      "admin.owner": "Propietario",
      "admin.password": "Contraseña",
      "admin.password_hint": "Deja en blanco para mantener la contraseña actual.",
      "admin.phone": "Teléfono",
      "admin.recent_bands": "Bandas recientes",
      "admin.recent_users": "Usuarios recientes",
      "admin.refresh": "Actualizar",
      "admin.refreshed": "Datos actualizados.",
      "admin.regular_users": "Usuarios",
      "admin.remove_member": "Eliminar miembro",
      "admin.role": "Rol",
      "admin.role_updated": "Rol actualizado.",
      "admin.save": "Guardar",
      "admin.search_bands": "Filtrar bandas por nombre...",
      "admin.search_songs": "Filtrar por canción, banda, tono o artista...",
      "admin.search_users": "Filtrar por nombre, correo o teléfono...",
      "admin.server_error": "Error al comunicarse con el servidor.",
      "admin.sessions": "Sesiones Activas",
      "admin.sessions_meta": "Tokens válidos ahora",
      "admin.song_count": "{count} canción(es)",
      "admin.song_created": "Canción creada.",
      "admin.song_deleted": "Canción eliminada.",
      "admin.song_needs_band": "Crea una banda antes de añadir canciones",
      "admin.song_updated": "Canción actualizada.",
      "admin.songs": "Canciones",
      "admin.songs_meta": "Temas en el repertorio",
      "admin.songs_not_found": "No se encontraron canciones.",
      "admin.songs_subtitle": "Mantenimiento global del repertorio y asignación de bandas.",
      "admin.stat_admins": "administrador(es)",
      "admin.stat_bands_meta": "Grupos registrados",
      "admin.tuning": "Afinación",
      "admin.type": "Tipo",
      "admin.user": "Usuario",
      "admin.user_created": "Usuario creado.",
      "admin.user_deleted": "Usuario eliminado.",
      "admin.user_updated": "Usuario actualizado.",
      "admin.users": "Usuarios",
      "admin.users_empty": "No hay usuarios registrados.",
      "admin.users_not_found": "No se encontraron usuarios.",
      "admin.users_subtitle": "Gestiona cuentas, permisos de administrador y restablecimiento de contraseñas.",
      "admin.view_all": "Ver todos →",
      "admin.view_all_f": "Ver todas →",
      "admin.you": "tú",
      "invite.band_mate": "Invitar miembro",
      "invite.copied": "¡Copiado!",
      "invite.error": "Error",
      "nav.menu": "Menú",
      "nav.band": "Banda",
      "nav.admin": "Administración",
      "nav.current_band": "Banda actual",
      "band.subtitle": "Integrantes, instrumentos e invitaciones de la banda.",
      "band.rename": "Renombrar banda",
      "band.members": "Integrantes",
      "band.name": "Nombre",
      "band.stage_name": "Nombre artístico",
      "band.instrument": "Instrumento",
      "band.role": "Rol",
      "band.role_owner": "Propietario",
      "band.role_member": "Miembro",
      "band.contact": "Contacto",
      "band.you": "tú",
      "band.edit": "Editar",
      "band.edit_member": "Editar integrante",
      "band.remove": "Quitar",
      "band.remove_title": "Quitar integrante",
      "band.remove_confirm": "Esta persona perderá el acceso a la banda:",
      "band.invites": "Invitaciones pendientes",
      "band.invites_hint": "Cada enlace sirve para una persona, con o sin cuenta.",
      "band.no_invites": "No hay invitaciones pendientes.",
      "band.new_invite": "Crear enlace de invitación",
      "band.copy": "Copiar enlace",
      "band.revoke": "Revocar",
      "band.expires": "Vence el",
      "band.saved": "Cambios guardados.",
      "band.removed": "Integrante quitado.",
      "band.revoked": "Invitación revocada.",
      "band.request_failed": "No se pudo completar la acción.",
      "band.create_title": "Crea tu banda",
      "band.create_name": "Nombre de la banda o artista",
      "band.create_submit": "Crear banda",
      "join.submit": "Unirse a la banda",
      "join.have_account": "¿Ya tienes cuenta? Inicia sesión para aceptar"
    }
  };

  function resolveLocale(raw) {
    const tag = String(raw || "").toLowerCase();
    if (tag.startsWith("en")) return "en";
    if (tag.startsWith("es")) return "es";
    return "pt-BR";
  }

  let currentLocale = "pt-BR";
  try {
    const saved = global.localStorage.getItem(STORAGE_KEY);
    currentLocale = saved ? resolveLocale(saved) : resolveLocale(global.navigator.language);
  } catch (_err) {
    currentLocale = "pt-BR";
  }

  /**
   * Mirrors the current locale into the cookie the server reads, so rendered
   * pages, API messages, and emails use the same language as this page.
   */
  function writeLocaleCookie() {
    const oneYear = 60 * 60 * 24 * 365;
    document.cookie = "repertorio_lang=" + encodeURIComponent(currentLocale) +
      "; path=/; max-age=" + oneYear + "; SameSite=Lax";
  }

  // The cookie can expire or be cleared while localStorage keeps the choice, so
  // it is rewritten on every load and not only when the language changes.
  writeLocaleCookie();

  function lookup(key) {
    const table = CATALOG[currentLocale] || CATALOG["pt-BR"];
    if (Object.prototype.hasOwnProperty.call(table, key)) return table[key];
    if (Object.prototype.hasOwnProperty.call(CATALOG["pt-BR"], key)) return CATALOG["pt-BR"][key];
    return null;
  }

  /**
   * Translates a key into the current locale, filling in {placeholders}.
   * Values are inserted as is: escape the result before using it as HTML.
   * @param {string} key Catalog key; returned unchanged when unknown.
   * @param {Object<string, *>} [params] Placeholder values by name.
   * @returns {string}
   */
  function t(key, params) {
    const val = lookup(key);
    const text = val !== null ? val : key;
    if (!params) return text;
    // One pass, so braces inside a value (such as a band name) stay literal.
    return text.replace(/\{(\w+)\}/g, function (placeholder, name) {
      return Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : placeholder;
    });
  }

  function applyDOM() {
    document.documentElement.lang = currentLocale;
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      const val = lookup(el.dataset.i18n);
      if (val !== null) el.textContent = val;
    });
    document.querySelectorAll("[data-i18n-placeholder]").forEach(function (el) {
      const val = lookup(el.dataset.i18nPlaceholder);
      if (val !== null) el.placeholder = val;
    });
    // Icon-only controls (such as the collapsed sidebar) carry their name in
    // attributes rather than in visible text.
    document.querySelectorAll("[data-i18n-label]").forEach(function (el) {
      const val = lookup(el.dataset.i18nLabel);
      if (val === null) return;
      el.setAttribute("aria-label", val);
      if (el.title) el.title = val;
    });
    document.querySelectorAll("[data-lang-btn]").forEach(function (btn) {
      const active = btn.dataset.langBtn === currentLocale;
      btn.setAttribute("aria-pressed", String(active));
      btn.style.fontWeight = active ? "700" : "400";
      btn.style.color = active ? "var(--sky-vivid)" : "var(--ink-muted)";
    });
  }

  function setLocale(next) {
    if (!SUPPORTED.includes(next)) next = "pt-BR";
    currentLocale = next;
    try {
      global.localStorage.setItem(STORAGE_KEY, next);
    } catch (_err) {
      // Ignore storage restrictions.
    }
    writeLocaleCookie();
    applyDOM();
    global.dispatchEvent(new CustomEvent("repertorio:lang", { detail: next }));
  }

  function mountSwitcher() {
    const slot = document.getElementById("lang-switcher-slot");
    const bar = document.createElement("nav");
    bar.setAttribute("aria-label", "Language");
    if (slot) {
      bar.className = "lang-switcher";
      bar.style.cssText =
        "display:flex;align-items:center;justify-content:center;gap:8px;font-size:0.78rem;";
    } else {
      bar.style.cssText =
        "display:flex;justify-content:flex-end;gap:10px;max-width:780px;margin:0 auto;padding:12px 24px 0;font-size:0.78rem;";
    }

    [
      { code: "pt-BR", label: "PT" },
      { code: "en", label: "EN" },
      { code: "es", label: "ES" }
    ].forEach(function (item) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.dataset.langBtn = item.code;
      btn.textContent = item.label;
      btn.style.cssText =
        "border:0;background:transparent;cursor:pointer;font-family:var(--font-body);padding:2px 6px;";
      btn.addEventListener("click", function () {
        setLocale(item.code);
      });
      bar.appendChild(btn);
    });

    if (slot) {
      slot.replaceChildren(bar);
    } else {
      document.body.prepend(bar);
    }
    applyDOM();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", mountSwitcher);
  } else {
    mountSwitcher();
  }

  global.RepertorioI18n = {
    t: t,
    setLocale: setLocale,
    getLocale: function () { return currentLocale; },
    applyDOM: applyDOM
  };
})(window, document);
