// Code generated from the admin .api contract. DO NOT EDIT.
export interface paths {
    "/admin-api/v1/auth/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Sign in; returns access token and sets HttpOnly refresh cookie */
        post: operations["authLogin"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Revoke current session and clear refresh cookie */
        post: operations["authLogout"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/auth/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Read the current administrator; checks live session state */
        get: operations["authCurrent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/auth/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Change password and revoke every administrator session */
        post: operations["authChangePassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/auth/refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Rotate HttpOnly refresh cookie and access token */
        post: operations["authRefresh"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/member/users": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListMemberUsers */
        get: operations["memberListMemberUsers"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/member/users/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** GetMemberUser */
        get: operations["memberGetMemberUser"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/member/users/{id}/status": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Enable or disable a member; disabling revokes all sessions */
        put: operations["memberSetMemberUserStatus"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/administrators": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListAdministrators */
        get: operations["managementListAdministrators"];
        put?: never;
        /** CreateAdministrator */
        post: operations["managementCreateAdministrator"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/administrators/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /** UpdateAdministrator */
        patch: operations["managementUpdateAdministrator"];
        trace?: never;
    };
    "/admin-api/v1/system/administrators/{id}/roles": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** AssignAdministratorRoles */
        put: operations["managementAssignAdministratorRoles"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/audit-logs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Audit search; page offset must be below 10000 and time window at most 366 days */
        get: operations["auditListAuditLogs"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/audit-logs/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** GetAuditLog */
        get: operations["auditGetAuditLog"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/dictionaries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListDictionaries */
        get: operations["settingsListDictionaries"];
        put?: never;
        /** CreateDictionary */
        post: operations["settingsCreateDictionary"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/dictionaries/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** GetDictionary */
        get: operations["settingsGetDictionary"];
        /** UpdateDictionary */
        put: operations["settingsUpdateDictionary"];
        post?: never;
        /** DeleteDictionary */
        delete: operations["settingsDeleteDictionary"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/files": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListFiles */
        get: operations["filesListFiles"];
        put?: never;
        /** CreateFile */
        post: operations["filesCreateFile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/files/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** DeleteFile */
        delete: operations["filesDeleteFile"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/files/{id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Private attachment stream; application/octet-stream, no JSON envelope on success. */
        get: operations["filesDownloadFile"];
        /** Raw application/octet-stream upload, at most 10 MiB; metadata must be created first. */
        put: operations["filesUploadFile"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/menus": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Read the editable navigation tree */
        get: operations["menusGetMenuTree"];
        put?: never;
        /** Create a directory, menu or button */
        post: operations["menusCreateMenu"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/menus/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Update a directory, menu or button */
        put: operations["menusUpdateMenu"];
        post?: never;
        /** Delete an unreferenced leaf */
        delete: operations["menusDeleteMenu"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/permissions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListPermissions */
        get: operations["managementListPermissions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/ping": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Probe API to system-rpc connectivity */
        get: operations["systemPing"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/roles": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListRoles */
        get: operations["managementListRoles"];
        put?: never;
        /** CreateRole */
        post: operations["managementCreateRole"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/roles/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** DeleteRole */
        delete: operations["managementDeleteRole"];
        options?: never;
        head?: never;
        /** UpdateRole */
        patch: operations["managementUpdateRole"];
        trace?: never;
    };
    "/admin-api/v1/system/roles/{id}/permissions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** GrantRole */
        put: operations["managementGrantRole"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/schedules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** List schedules, registered jobs and scheduler timezone */
        get: operations["schedulesListSchedules"];
        put?: never;
        /** Create a schedule for a registered job with a five-field cron expression */
        post: operations["schedulesCreateSchedule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/schedules/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Edit or toggle a schedule, checking its revision */
        put: operations["schedulesUpdateSchedule"];
        post?: never;
        /** Delete a disabled custom schedule */
        delete: operations["schedulesDeleteSchedule"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/schedules/{id}/run": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Enqueue one manual run without changing the next scheduled time */
        post: operations["filesRunSchedule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListSettings */
        get: operations["settingsListSettings"];
        put?: never;
        /** CreateSetting */
        post: operations["settingsCreateSetting"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/settings/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** UpdateSetting */
        put: operations["settingsUpdateSetting"];
        post?: never;
        /** DeleteSetting */
        delete: operations["settingsDeleteSetting"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/tasks": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** ListTasks */
        get: operations["filesListTasks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/tasks/dictionary-export": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** ExportDictionaries */
        post: operations["filesExportDictionaries"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin-api/v1/system/tasks/{id}/retry": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** RetryTask */
        post: operations["filesRetryTask"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        ActionData: {
            success: boolean;
        };
        ActionResponse: {
            code: number;
            data: components["schemas"]["ActionData"];
            message: string;
            traceId: string;
        };
        AdminProfile: {
            displayName: string;
            id: string;
            username: string;
        };
        AdministratorListData: {
            items: components["schemas"]["AdministratorRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        AdministratorListResponse: {
            code: number;
            data: components["schemas"]["AdministratorListData"];
            message: string;
            traceId: string;
        };
        AdministratorRecord: {
            createdAt: string;
            displayName: string;
            enabled: boolean;
            id: string;
            manageable: boolean;
            revision: string;
            roleIds: string[];
            roleNames: string[];
            username: string;
        };
        AdministratorResponse: {
            code: number;
            data: components["schemas"]["AdministratorRecord"];
            message: string;
            traceId: string;
        };
        AssignAdministratorRolesRequest: {
            revision: string;
            roleIds: string[];
        };
        AuditAction: {
            code: string;
            name: string;
        };
        AuditChange: {
            after: string[];
            before: string[];
            field: string;
            label: string;
        };
        AuditLogDetailData: {
            changes: components["schemas"]["AuditChange"][];
            record: components["schemas"]["AuditLogRecord"];
        };
        AuditLogDetailResponse: {
            code: number;
            data: components["schemas"]["AuditLogDetailData"];
            message: string;
            traceId: string;
        };
        AuditLogListData: {
            actions: components["schemas"]["AuditAction"][];
            items: components["schemas"]["AuditLogRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        AuditLogListResponse: {
            code: number;
            data: components["schemas"]["AuditLogListData"];
            message: string;
            traceId: string;
        };
        AuditLogRecord: {
            action: string;
            actionName: string;
            actorId: string;
            actorName: string;
            actorUsername: string;
            createdAt: string;
            id: string;
            source: string;
            targetId: string;
            targetKey: string;
            targetName: string;
            targetType: string;
            traceId: string;
        };
        AuthData: {
            accessToken: string;
            admin: components["schemas"]["AdminProfile"];
            expiresAt: string;
        };
        AuthResponse: {
            code: number;
            data: components["schemas"]["AuthData"];
            message: string;
            traceId: string;
        };
        ChangePasswordRequest: {
            currentPassword: string;
            newPassword: string;
        };
        CreateAdministratorRequest: {
            displayName: string;
            password: string;
            username: string;
        };
        CreateDictionaryRequest: {
            code: string;
            description: string;
            enabled: boolean;
            items: components["schemas"]["DictionaryItem"][];
            name: string;
        };
        CreateFileRequest: {
            contentType: string;
            name: string;
            size: number;
        };
        CreateMenuRequest: {
            component?: string;
            enabled: boolean;
            hidden: boolean;
            icon?: string;
            kind: string;
            parentId: string;
            path?: string;
            permission?: string;
            revision: string;
            sort: number;
            title: string;
        };
        CreateRoleRequest: {
            code: string;
            description: string;
            name: string;
        };
        CreateScheduleRequest: {
            cron: string;
            enabled: boolean;
            kind: string;
            misfire: string;
            name: string;
        };
        CreateSettingRequest: {
            code: string;
            description: string;
            dictionaryCode?: string;
            enabled: boolean;
            name: string;
            type: string;
            value: string;
        };
        CurrentData: {
            admin: components["schemas"]["AdminProfile"];
            navigation: components["schemas"]["MenuTree"];
            permissions: string[];
            policyVersion: string;
            roles: string[];
            superAdmin: boolean;
        };
        CurrentResponse: {
            code: number;
            data: components["schemas"]["CurrentData"];
            message: string;
            traceId: string;
        };
        DeleteMenuRequest: Record<string, never>;
        DeleteRoleRequest: Record<string, never>;
        DeleteScheduleRequest: Record<string, never>;
        DeleteSettingResourceRequest: Record<string, never>;
        DictionaryDetailData: {
            items: components["schemas"]["DictionaryItem"][];
            record: components["schemas"]["DictionaryRecord"];
        };
        DictionaryItem: {
            enabled: boolean;
            label: string;
            sort: number;
            value: string;
        };
        DictionaryListData: {
            items: components["schemas"]["DictionaryRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        DictionaryListResponse: {
            code: number;
            data: components["schemas"]["DictionaryListData"];
            message: string;
            traceId: string;
        };
        DictionaryRecord: {
            code: string;
            createdAt: string;
            description: string;
            enabled: boolean;
            id: string;
            itemCount: number;
            name: string;
            revision: string;
        };
        DictionaryResponse: {
            code: number;
            data: components["schemas"]["DictionaryDetailData"];
            message: string;
            traceId: string;
        };
        ExportDictionariesRequest: {
            requestKey: string;
        };
        FileData: {
            record: components["schemas"]["FileRecord"];
        };
        FileRecord: {
            contentType: string;
            createdAt: string;
            id: string;
            name: string;
            sha256: string;
            size: number;
            source: string;
            status: string;
        };
        FileResponse: {
            code: number;
            data: components["schemas"]["FileData"];
            message: string;
            traceId: string;
        };
        FileTaskIDRequest: Record<string, never>;
        FilesData: {
            items: components["schemas"]["FileRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        FilesResponse: {
            code: number;
            data: components["schemas"]["FilesData"];
            message: string;
            traceId: string;
        };
        GetAuditLogRequest: Record<string, never>;
        GetDictionaryRequest: Record<string, never>;
        GrantRoleRequest: {
            menuRevision: string;
            permissions: string[];
            revision: string;
        };
        ListAuditLogsRequest: Record<string, never>;
        ListFilesTasksRequest: Record<string, never>;
        ListManagementRequest: Record<string, never>;
        LoginRequest: {
            password: string;
            username: string;
        };
        MemberUserDetail: {
            recentEvents: components["schemas"]["MemberUserEvent"][];
            user: components["schemas"]["MemberUserRecord"];
        };
        MemberUserEvent: {
            action: string;
            actorId: string;
            actorKind: string;
            createdAt: string;
            id: string;
            traceId: string;
        };
        MemberUserID: Record<string, never>;
        MemberUserListData: {
            items: components["schemas"]["MemberUserRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        MemberUserListResponse: {
            code: number;
            data: components["schemas"]["MemberUserListData"];
            message: string;
            traceId: string;
        };
        MemberUserRecord: {
            createdAt: string;
            enabled: boolean;
            id: string;
            lastLoginAt: string;
            nickname: string;
            revision: string;
            updatedAt: string;
            username: string;
        };
        MemberUserResponse: {
            code: number;
            data: components["schemas"]["MemberUserDetail"];
            message: string;
            traceId: string;
        };
        MenuButton: {
            active: boolean;
            assigned: boolean;
            builtIn: boolean;
            enabled: boolean;
            id: string;
            permission: string;
            requires: string[];
            sort: number;
            title: string;
        };
        MenuGroup: {
            builtIn: boolean;
            enabled: boolean;
            hidden: boolean;
            icon: string;
            id: string;
            pages: components["schemas"]["MenuPage"][];
            sort: number;
            title: string;
        };
        MenuPage: {
            active: boolean;
            assigned: boolean;
            builtIn: boolean;
            buttons: components["schemas"]["MenuButton"][];
            component: string;
            enabled: boolean;
            hidden: boolean;
            icon: string;
            id: string;
            path: string;
            permission: string;
            requires: string[];
            sort: number;
            title: string;
        };
        MenuTree: {
            groups: components["schemas"]["MenuGroup"][];
            revision: string;
        };
        MenuTreeResponse: {
            code: number;
            data: components["schemas"]["MenuTree"];
            message: string;
            traceId: string;
        };
        PingData: {
            service: string;
            time: string;
            version: string;
        };
        PingResponse: {
            code: number;
            data: components["schemas"]["PingData"];
            message: string;
            traceId: string;
        };
        RefreshRequest: Record<string, never>;
        RoleListData: {
            items: components["schemas"]["RoleRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        RoleListResponse: {
            code: number;
            data: components["schemas"]["RoleListData"];
            message: string;
            traceId: string;
        };
        RoleRecord: {
            assignable: boolean;
            builtIn: boolean;
            code: string;
            description: string;
            enabled: boolean;
            id: string;
            manageable: boolean;
            memberCount: number;
            name: string;
            permissions: string[];
            revision: string;
        };
        RoleResponse: {
            code: number;
            data: components["schemas"]["RoleRecord"];
            message: string;
            traceId: string;
        };
        RunScheduleRequest: {
            requestKey: string;
            revision: string;
        };
        ScheduleKind: {
            code: string;
            name: string;
        };
        ScheduleListData: {
            items: components["schemas"]["ScheduleRecord"][];
            kinds: components["schemas"]["ScheduleKind"][];
            page: number;
            pageSize: number;
            timezone: string;
            total: number;
        };
        ScheduleListResponse: {
            code: number;
            data: components["schemas"]["ScheduleListData"];
            message: string;
            traceId: string;
        };
        ScheduleRecord: {
            builtin: boolean;
            cron: string;
            enabled: boolean;
            id: string;
            kind: string;
            lastError: string;
            lastStatus: string;
            lastTaskId: string;
            misfire: string;
            name: string;
            nextRunAt: string;
            retryAfter: string;
            revision: string;
        };
        SetMemberUserStatusRequest: {
            enabled: boolean;
            revision: string;
        };
        SettingListData: {
            items: components["schemas"]["SettingRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        SettingListResponse: {
            code: number;
            data: components["schemas"]["SettingListData"];
            message: string;
            traceId: string;
        };
        SettingRecord: {
            code: string;
            createdAt: string;
            description: string;
            dictionaryCode?: string;
            dictionaryName?: string;
            enabled: boolean;
            id: string;
            name: string;
            revision: string;
            rule?: components["schemas"]["SettingRule"];
            type: string;
            value: string;
            valueLabel?: string;
        };
        SettingResponse: {
            code: number;
            data: components["schemas"]["SettingRecord"];
            message: string;
            traceId: string;
        };
        SettingRule: {
            max: number;
            min: number;
            permission: string;
        };
        TaskData: {
            record: components["schemas"]["TaskRecord"];
        };
        TaskRecord: {
            attempts: number;
            createdAt: string;
            error: string;
            fileId: string;
            id: string;
            kind: string;
            maxAttempts: number;
            nextRunAt: string;
            retryable: boolean;
            scheduleName: string;
            scheduledAt: string;
            status: string;
            traceId: string;
            trigger: string;
            updatedAt: string;
        };
        TaskResponse: {
            code: number;
            data: components["schemas"]["TaskData"];
            message: string;
            traceId: string;
        };
        TasksData: {
            items: components["schemas"]["TaskRecord"][];
            page: number;
            pageSize: number;
            total: number;
        };
        TasksResponse: {
            code: number;
            data: components["schemas"]["TasksData"];
            message: string;
            traceId: string;
        };
        UpdateAdministratorRequest: {
            displayName: string;
            enabled: boolean;
            revision: string;
        };
        UpdateDictionaryRequest: {
            description: string;
            enabled: boolean;
            items: components["schemas"]["DictionaryItem"][];
            name: string;
            revision: string;
        };
        UpdateMenuRequest: {
            component?: string;
            enabled: boolean;
            hidden: boolean;
            icon?: string;
            kind: string;
            parentId: string;
            path?: string;
            permission?: string;
            revision: string;
            sort: number;
            title: string;
        };
        UpdateRoleRequest: {
            description: string;
            enabled: boolean;
            name: string;
            revision: string;
        };
        UpdateScheduleRequest: {
            cron: string;
            enabled: boolean;
            misfire: string;
            name: string;
            revision: string;
        };
        UpdateSettingRequest: {
            description: string;
            dictionaryCode?: string;
            enabled: boolean;
            name: string;
            revision: string;
            value: string;
        };
        ErrorResponse: {
            code: number;
            message: string;
            /** @enum {unknown|null} */
            data: null;
            traceId: string;
        };
    };
    responses: {
        /** @description Use code for error handling and traceId for troubleshooting. */
        Error: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["ErrorResponse"];
            };
        };
    };
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    authLogin: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["LoginRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    /** @description Host-only refresh cookie (default admin_refresh, custom projects use PROJECT_NAME_admin_refresh); HttpOnly; SameSite=Strict; Path=/admin-api/v1/auth; Secure over HTTPS. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    authLogout: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    authCurrent: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CurrentResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    authChangePassword: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ChangePasswordRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    authRefresh: {
        parameters: {
            query?: never;
            header: {
                "X-Refresh-Key"?: string;
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    /** @description Host-only refresh cookie (default admin_refresh, custom projects use PROJECT_NAME_admin_refresh); HttpOnly; SameSite=Strict; Path=/admin-api/v1/auth; Secure over HTTPS. */
                    "Set-Cookie"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuthResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    memberListMemberUsers: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberUserListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    memberGetMemberUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MemberUserResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    memberSetMemberUserStatus: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetMemberUserStatusRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementListAdministrators: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdministratorListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementCreateAdministrator: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateAdministratorRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdministratorResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementUpdateAdministrator: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateAdministratorRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementAssignAdministratorRoles: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssignAdministratorRolesRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    auditListAuditLogs: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                action?: string;
                actorId?: string;
                traceId?: string;
                /** @description Inclusive RFC3339 timestamp; defaults to 90 days before to. */
                from?: string;
                /** @description Exclusive RFC3339 timestamp; defaults to now. Maximum window: 366 days. */
                to?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuditLogListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    auditGetAuditLog: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AuditLogDetailResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsListDictionaries: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DictionaryListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsCreateDictionary: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateDictionaryRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DictionaryResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsGetDictionary: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DictionaryResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsUpdateDictionary: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateDictionaryRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsDeleteDictionary: {
        parameters: {
            query: {
                revision: string;
            };
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesListFiles: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                status?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FilesResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesCreateFile: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateFileRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FileResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesDeleteFile: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesDownloadFile: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Private attachment; no JSON envelope. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/octet-stream": string;
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesUploadFile: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        /** @description Raw file body, at most 10 MiB. Create metadata first. */
        requestBody: {
            content: {
                "application/octet-stream": string;
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FileResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    menusGetMenuTree: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuTreeResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    menusCreateMenu: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMenuRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuTreeResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    menusUpdateMenu: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMenuRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuTreeResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    menusDeleteMenu: {
        parameters: {
            query: {
                revision: string;
            };
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuTreeResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementListPermissions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MenuTreeResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    systemPing: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PingResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementListRoles: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RoleListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementCreateRole: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateRoleRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RoleResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementDeleteRole: {
        parameters: {
            query: {
                revision: string;
            };
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementUpdateRole: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateRoleRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    managementGrantRole: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["GrantRoleRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    schedulesListSchedules: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ScheduleListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    schedulesCreateSchedule: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateScheduleRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    schedulesUpdateSchedule: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateScheduleRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    schedulesDeleteSchedule: {
        parameters: {
            query: {
                revision: string;
            };
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesRunSchedule: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RunScheduleRequest"];
            };
        };
        responses: {
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaskResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsListSettings: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                /** @example all */
                enabled: "all" | "enabled" | "disabled";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SettingListResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsCreateSetting: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateSettingRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SettingResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsUpdateSetting: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateSettingRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    settingsDeleteSetting: {
        parameters: {
            query: {
                revision: string;
            };
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesListTasks: {
        parameters: {
            query: {
                /** @example 1 */
                page: number;
                /** @example 20 */
                pageSize: number;
                keyword?: string;
                status?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TasksResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesExportDictionaries: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ExportDictionariesRequest"];
            };
        };
        responses: {
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaskResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
    filesRetryTask: {
        parameters: {
            query?: never;
            header: {
                /** @description Required for same-origin write requests, including CLI clients. */
                "X-CSRF": "1";
            };
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActionResponse"];
                };
            };
            400: components["responses"]["Error"];
            401: components["responses"]["Error"];
            403: components["responses"]["Error"];
            404: components["responses"]["Error"];
            408: components["responses"]["Error"];
            409: components["responses"]["Error"];
            429: components["responses"]["Error"];
            500: components["responses"]["Error"];
            503: components["responses"]["Error"];
            504: components["responses"]["Error"];
        };
    };
}
