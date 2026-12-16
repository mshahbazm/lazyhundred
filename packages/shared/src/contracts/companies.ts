// What we know about a company, as jobs show it. Filled by the API's enricher
// (apps/backend/enrich): the company's own homepage, its jobs, and one model
// call for the industry. Unknown is null, never a guess; a fact
// that is an estimate says so.

import type { JobCategory, JobSalaryUnit } from './jobs'

/**
 * What a company does, one value per company: a fixed list, so recruiters
 * can filter and count by it. A job's role is its `category`, not this.
 */
export type Industry =
  | 'software' // software products, SaaS
  | 'it_services' // IT services, outsourced development, managed IT
  | 'cybersecurity'
  | 'ai_data' // AI and data products
  | 'hardware_semiconductors' // computer hardware, chips, electronics
  | 'telecommunications'
  | 'internet_marketplaces' // consumer internet, marketplaces, social, search
  | 'fintech'
  | 'banking'
  | 'insurance'
  | 'investment_management' // asset management, private equity, venture capital
  | 'crypto_blockchain'
  | 'ecommerce' // online stores and the brands that sell mainly online
  | 'retail' // shops, wholesale
  | 'consumer_goods'
  | 'food_beverage'
  | 'hospitality_travel' // hotels, restaurants, travel, airlines' travel side
  | 'healthcare_services' // hospitals, clinics, care homes, home care
  | 'biotech_pharma'
  | 'medical_devices'
  | 'health_tech' // software for health and care
  | 'education' // schools, universities, edtech, training
  | 'government_public_sector'
  | 'nonprofit'
  | 'media_entertainment' // publishing, film, music, streaming, news
  | 'gaming'
  | 'marketing_advertising' // agencies and ad tech
  | 'staffing_recruiting' // recruitment agencies, staffing firms, executive search
  | 'outsourcing_bpo' // call centres, back office, virtual assistants
  | 'consulting' // management, strategy and other professional services
  | 'legal'
  | 'accounting'
  | 'real_estate'
  | 'construction' // construction, architecture, engineering firms
  | 'manufacturing' // industrial manufacturing, machinery
  | 'automotive'
  | 'aerospace_defense'
  | 'energy_utilities' // oil, gas, power, water
  | 'climate_cleantech' // renewables, sustainability
  | 'logistics_transportation' // shipping, freight, delivery, mobility
  | 'agriculture'
  | 'chemicals_materials' // chemicals, mining, metals
  | 'other'

/** Headcount bands, as company profiles usually give them. */
export type CompanySize = '1-10' | '11-50' | '51-200' | '201-500' | '501-1000' | '1001-5000' | '5001-10000' | '10001+'

/** The company's own profiles elsewhere, as its homepage links them. */
export type CompanyLinkSite = 'linkedin' | 'x' | 'facebook' | 'instagram' | 'youtube' | 'tiktok' | 'github' | 'glassdoor' | 'crunchbase'
export type CompanyLinks = Partial<Record<CompanyLinkSite, string>>

/** The company behind a job, in full (GET /v1/jobs/:id → `company`). */
export type CompanyProfile = {
  id: string
  name: string
  /** Bare domain, e.g. pavago.com. */
  website: string | null
  logoUrl: string | null
  /** In the company's own words (its homepage), at most ~500 characters. */
  description: string | null
  /** Null until we know, or when none fits ('other' is never sent). */
  industry: Industry | null
  /** `estimated`: worked out from how many jobs it has open, not stated by the company. */
  size: { band: CompanySize; estimated: boolean } | null
  /** As the company states it. */
  employeeCount: number | null
  foundedYear: number | null
  /** Where it is based: ISO alpha-2 country and city, the company's stated address when it gives one, else worked out from its jobs. */
  country: string | null
  city: string | null
  links: CompanyLinks
  /** The roles it mostly hires for, most first. */
  focusCategories: JobCategory[]
  /** From its open jobs now. */
  hiring: {
    openJobs: number
    /** Open jobs we first saw in the last 30 days. */
    newLast30Days: number
    /** Share of open jobs that are remote, 0–100; null with no open jobs. */
    remotePercent: number | null
    /** The typical advertised pay (medians), in the currency and unit most of its jobs use; null when none states pay. */
    pay: { currency: string; unit: JobSalaryUnit; min: number | null; max: number | null } | null
  }
}
