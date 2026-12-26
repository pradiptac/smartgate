// Package rbac decides what a signed-in user may do and where.
package rbac

// Permission is a single capability. Code checks permissions and never role names.
type Permission string

// Every permission. The same list is inserted by migration 00004; a test compares them.
const (
	TenantRead             Permission = "tenant.read"
	TenantUpdate           Permission = "tenant.update"
	SettingsManage         Permission = "settings.manage"
	OrganizationRead       Permission = "organization.read"
	OrganizationManage     Permission = "organization.manage"
	EmployeeRead           Permission = "employee.read"
	EmployeeCreate         Permission = "employee.create"
	EmployeeUpdate         Permission = "employee.update"
	EmployeeSuspend        Permission = "employee.suspend"
	UserRead               Permission = "user.read"
	UserManage             Permission = "user.manage"
	RoleRead               Permission = "role.read"
	RoleManage             Permission = "role.manage"
	VisitorRead            Permission = "visitor.read"
	VisitorCreate          Permission = "visitor.create"
	VisitorUpdate          Permission = "visitor.update"
	VisitorRestrict        Permission = "visitor.restrict"
	VisitorDelete          Permission = "visitor.delete"
	VisitorDocumentRead    Permission = "visitor.document.read"
	VisitorDocumentReview  Permission = "visitor.document.review"
	VisitorManualCheckout  Permission = "visitor.manual_checkout"
	BookingCreate          Permission = "booking.create"
	BookingRead            Permission = "booking.read"
	BookingReadOwn         Permission = "booking.read.own"
	BookingUpdate          Permission = "booking.update"
	BookingCancel          Permission = "booking.cancel"
	BookingApproveOwn      Permission = "booking.approve.own"
	BookingRejectOwn       Permission = "booking.reject.own"
	BookingApproveOverride Permission = "booking.approve.override"
	PassRead               Permission = "pass.read"
	PassIssue              Permission = "pass.issue"
	PassRevoke             Permission = "pass.revoke"
	PassTemplateManage     Permission = "pass.template.manage"
	GateManage             Permission = "gate.manage"
	GateScan               Permission = "gate.scan"
	GateEntryAuthorize     Permission = "gate.entry.authorize"
	GateExitAuthorize      Permission = "gate.exit.authorize"
	GateExceptionAuthorize Permission = "gate.exception.authorize"
	GateEventRead          Permission = "gate.event.read"
	DeviceRegister         Permission = "device.register"
	DeviceManage           Permission = "device.manage"
	EmergencyRead          Permission = "emergency.read"
	EmergencyAlert         Permission = "emergency.alert"
	ReportRead             Permission = "report.read"
	ReportExport           Permission = "report.export"
	AuditRead              Permission = "audit.read"
	BillingManage          Permission = "billing.manage"
	TenantExport           Permission = "tenant.export"
	SignInManage           Permission = "sign_in.manage"
)

// All lists the catalogue.
var All = []Permission{
	TenantRead, TenantUpdate, SettingsManage, OrganizationRead, OrganizationManage,
	EmployeeRead, EmployeeCreate, EmployeeUpdate, EmployeeSuspend, UserRead, UserManage,
	RoleRead, RoleManage, VisitorRead, VisitorCreate, VisitorUpdate, VisitorRestrict, VisitorDelete,
	VisitorDocumentRead, VisitorDocumentReview, VisitorManualCheckout, BookingCreate,
	BookingRead, BookingReadOwn, BookingUpdate, BookingCancel, BookingApproveOwn,
	BookingRejectOwn, BookingApproveOverride, PassRead, PassIssue, PassRevoke,
	PassTemplateManage, GateManage, GateScan, GateEntryAuthorize, GateExitAuthorize,
	GateExceptionAuthorize, GateEventRead, DeviceRegister, DeviceManage, EmergencyRead, EmergencyAlert, ReportRead, ReportExport,
	AuditRead, BillingManage, TenantExport, SignInManage,
}

// SystemRole is a role that every tenant starts with and cannot change.
type SystemRole struct {
	Key         string
	Name        string
	Description string
	RequiresMFA bool
	Permissions []Permission
}

// Keys of the system roles.
const (
	RoleTenantAdmin        = "tenant_admin"
	RoleHRAdmin            = "hr_admin"
	RoleReception          = "reception"
	RoleSecurity           = "security"
	RoleSecuritySupervisor = "security_supervisor"
	RoleEmployee           = "employee"
	RoleAuditor            = "auditor"
)

var gateOperator = []Permission{
	GateScan, GateEntryAuthorize, GateExitAuthorize, GateEventRead, DeviceRegister, EmergencyRead,
}

// SystemRoles follows the matrix in blueprint section 8.1.
var SystemRoles = []SystemRole{
	{
		Key: RoleTenantAdmin, Name: "Administrator", RequiresMFA: true,
		Description: "Full control of the organization's account.",
		Permissions: All,
	},
	{
		Key: RoleHRAdmin, Name: "HR administrator",
		Description: "Manages employees and sees visitor activity.",
		Permissions: []Permission{
			OrganizationRead, EmployeeRead, EmployeeCreate, EmployeeUpdate, EmployeeSuspend, UserRead,
			VisitorRead, BookingRead, BookingCreate, GateEventRead, ReportRead,
		},
	},
	{
		Key: RoleReception, Name: "Reception",
		Description: "Registers visitors, verifies identity documents and operates the desk.",
		Permissions: append([]Permission{
			OrganizationRead, EmployeeRead, VisitorRead, VisitorCreate, VisitorUpdate, VisitorDocumentRead,
			VisitorDocumentReview, BookingRead, BookingCreate, BookingUpdate, BookingCancel, PassRead,
			PassIssue, PassRevoke, ReportRead,
		}, gateOperator...),
	},
	{
		Key: RoleSecurity, Name: "Security",
		Description: "Scans passes and authorizes entry and exit at assigned gates.",
		Permissions: append([]Permission{PassRead}, gateOperator...),
	},
	{
		Key: RoleSecuritySupervisor, Name: "Security supervisor",
		Description: "Security, plus devices and people who come or leave without a scan.",
		Permissions: append([]Permission{PassRead, DeviceManage, GateExceptionAuthorize, VisitorManualCheckout, EmergencyAlert, ReportRead}, gateOperator...),
	},
	{
		Key: RoleEmployee, Name: "Employee",
		Description: "Invites visitors and decides requests to meet them.",
		Permissions: []Permission{BookingCreate, BookingReadOwn, BookingApproveOwn, BookingRejectOwn},
	},
	{
		Key: RoleAuditor, Name: "Auditor",
		Description: "Reads records and reports. Cannot change anything.",
		Permissions: []Permission{
			TenantRead, OrganizationRead, EmployeeRead, UserRead, RoleRead, VisitorRead, BookingRead,
			PassRead, GateEventRead, ReportRead, AuditRead,
		},
	},
}
