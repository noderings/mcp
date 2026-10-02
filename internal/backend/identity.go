package backend

func identityFromOrganizations(orgID string, orgs []OrganizationSummary) (*Identity, error) {
	id := &Identity{IsService: true, OrgID: orgID}
	if orgID != "" {
		for i := range orgs {
			if orgs[i].ID == orgID {
				id.Name = orgs[i].Name
				id.OrgType = orgs[i].Type
				return id, nil
			}
		}
		return nil, errNotFound("organization")
	}
	if len(orgs) == 1 {
		id.OrgID = orgs[0].ID
		id.Name = orgs[0].Name
		id.OrgType = orgs[0].Type
	}
	return id, nil
}
