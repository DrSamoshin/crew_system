package server

// WithSales turns on the sales feature: in the roles endpoints the sales rights are offered and a role
// can be given them. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func (s *Server) WithSales() *Server {
	s.sales = true
	return s
}
