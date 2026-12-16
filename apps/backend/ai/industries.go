package ai

// Industries is what a company does, one value per company: a fixed list, so
// recruiters can filter and count by it (app.employers.industry). Same list
// and order as packages/shared/src/contracts/companies.ts INDUSTRIES.
var Industries = []string{
	"software",    // software products, SaaS
	"it_services", // IT services, outsourced development, managed IT
	"cybersecurity",
	"ai_data",                 // AI and data products
	"hardware_semiconductors", // computer hardware, chips, electronics
	"telecommunications",
	"internet_marketplaces", // consumer internet, marketplaces, social, search
	"fintech",
	"banking",
	"insurance",
	"investment_management", // asset management, private equity, venture capital
	"crypto_blockchain",
	"ecommerce", // online stores and the brands that sell mainly online
	"retail",    // shops, wholesale
	"consumer_goods",
	"food_beverage",
	"hospitality_travel",  // hotels, restaurants, travel, airlines' travel side
	"healthcare_services", // hospitals, clinics, care homes, home care
	"biotech_pharma",
	"medical_devices",
	"health_tech", // software for health and care
	"education",   // schools, universities, edtech, training
	"government_public_sector",
	"nonprofit",
	"media_entertainment", // publishing, film, music, streaming, news
	"gaming",
	"marketing_advertising", // agencies and ad tech
	"staffing_recruiting",   // recruitment agencies, staffing firms, executive search
	"outsourcing_bpo",       // call centres, back office, virtual assistants
	"consulting",            // management, strategy and other professional services
	"legal",
	"accounting",
	"real_estate",
	"construction",  // construction, architecture, engineering firms
	"manufacturing", // industrial manufacturing, machinery
	"automotive",
	"aerospace_defense",
	"energy_utilities",         // oil, gas, power, water
	"climate_cleantech",        // renewables, sustainability
	"logistics_transportation", // shipping, freight, delivery, mobility
	"agriculture",
	"chemicals_materials", // chemicals, mining, metals
	"other",
}
